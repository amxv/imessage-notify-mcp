package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

// maxTextLength is Linq's limit for a text part (TextPart.value maxLength in
// https://cdn.linqapp.com/openapi/linq-api-v3.yaml). Linq measures text in
// UTF-16 code units, so most characters count as 1 and some emoji as 2.
const maxTextLength = 10000

// linqBaseURL is the Linq Partner API root. Tests point it at a fake server.
var linqBaseURL = "https://api.linqapp.com/api/partner"

var linqHTTP = &http.Client{Timeout: 30 * time.Second}

// settleChecks are the delays before re-reading a sent message. Linq reports
// the transport known at send time and can revise it shortly after (notably
// iMessage to SMS), so the tool reports the service from a later read.
var settleChecks = []time.Duration{2 * time.Second, 3 * time.Second}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

var messageID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// linqConfig is the server-side send configuration. The recipient is fixed:
// tools never choose who receives a message.
type linqConfig struct {
	apiKey    string
	recipient string
}

// linqConfigFromEnv reads LINQ_API_KEY and IMESSAGE_RECIPIENT.
func linqConfigFromEnv() (linqConfig, error) {
	config := linqConfig{
		apiKey:    strings.TrimSpace(os.Getenv("LINQ_API_KEY")),
		recipient: strings.TrimSpace(os.Getenv("IMESSAGE_RECIPIENT")),
	}
	if config.apiKey == "" || config.recipient == "" {
		return linqConfig{}, errors.New("the server is missing LINQ_API_KEY or IMESSAGE_RECIPIENT")
	}
	if !e164.MatchString(config.recipient) && !strings.Contains(config.recipient, "@") {
		return linqConfig{}, errors.New("IMESSAGE_RECIPIENT must be an E.164 phone number such as +14155550123 or an Apple ID email")
	}
	return config, nil
}

// validateText enforces Linq's text rules before anything is sent.
func validateText(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("text is empty")
	}
	if n := len(utf16.Encode([]rune(text))); n > maxTextLength {
		return fmt.Errorf("text is %d characters (UTF-16 code units); Linq allows at most %d", n, maxTextLength)
	}
	return nil
}

type sentMessage struct {
	MessageID string
	Service   string
	Status    string // delivery_status from the last read, if any
}

// sendText sends one text message to the configured recipient with
// POST /v3/messages, which picks the sending line and reuses the existing chat.
// A non-empty replyTo (a Linq message id) sends it as a threaded reply, which
// iMessage shows quoting that message.
func sendText(ctx context.Context, config linqConfig, text, replyTo string) (sentMessage, error) {
	message := map[string]any{
		"parts": []map[string]string{{"type": "text", "value": text}},
		// iMessage only. Without it Linq auto-selects the service and
		// sent this chat's texts over SMS even though the recipient has
		// iMessage. Linq marks the field deprecated, but it is the only
		// way to rule out SMS/RCS: the send fails instead of downgrading.
		"preferred_service": "iMessage",
	}
	if replyTo != "" {
		message["reply_to"] = map[string]string{"message_id": replyTo}
	}
	body, err := json.Marshal(map[string]any{"to": []string{config.recipient}, "message": message})
	if err != nil {
		return sentMessage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, linqBaseURL+"/v3/messages", bytes.NewReader(body))
	if err != nil {
		return sentMessage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+config.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := linqHTTP.Do(req)
	if err != nil {
		// The URL and error carry no credentials; the key is only in a header.
		return sentMessage{}, fmt.Errorf("could not reach Linq: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return sentMessage{}, linqError(resp, raw)
	}
	var out struct {
		Service string `json:"service"`
		Message struct {
			ID      string `json:"id"`
			Service string `json:"service"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return sentMessage{}, fmt.Errorf("Linq accepted the message but returned an unreadable response: %w", err)
	}
	sent := sentMessage{MessageID: out.Message.ID, Service: out.Message.Service}
	if sent.Service == "" {
		sent.Service = out.Service
	}
	settle(ctx, config, &sent)
	if sent.Status == "failed" {
		return sentMessage{}, fmt.Errorf("Linq could not deliver the message over iMessage (message %s failed); nothing was sent by SMS", sent.MessageID)
	}
	return sent, nil
}

// settle re-reads the message with GET /v3/messages/{id} so the reported
// service is the settled one. It stops early once the message is delivered and
// keeps the send-time service if a read fails.
func settle(ctx context.Context, config linqConfig, sent *sentMessage) {
	if sent.MessageID == "" {
		return
	}
	for _, wait := range settleChecks {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		msg, err := getMessage(ctx, config, sent.MessageID)
		if err != nil {
			return
		}
		if msg.Service != "" {
			sent.Service = msg.Service
		}
		sent.Status = msg.DeliveryStatus
		if msg.DeliveryStatus == "delivered" || msg.DeliveryStatus == "read" {
			return
		}
	}
}

// linqMessage is the part of a Linq message (GET /v3/messages/{id}) the server reads.
type linqMessage struct {
	ID             string     `json:"id"`
	Service        string     `json:"service"`
	DeliveryStatus string     `json:"delivery_status"`
	IsFromMe       bool       `json:"is_from_me"`
	Parts          []linqPart `json:"parts"`
}

// linqPart is one part of a message: text, media or a link.
type linqPart struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Filename string `json:"filename"`
	MimeType string `json:"mime_type"`
	URL      string `json:"url"`
}

// getMessage reads one message with GET /v3/messages/{id}.
func getMessage(ctx context.Context, config linqConfig, id string) (linqMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, linqBaseURL+"/v3/messages/"+url.PathEscape(id), nil)
	if err != nil {
		return linqMessage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+config.apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := linqHTTP.Do(req)
	if err != nil {
		return linqMessage{}, fmt.Errorf("could not reach Linq: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return linqMessage{}, linqError(resp, raw)
	}
	var msg linqMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return linqMessage{}, fmt.Errorf("unreadable Linq message: %w", err)
	}
	return msg, nil
}

// chatAction posts a chat-level signal: "read" (POST /v3/chats/{id}/read)
// marks every message read, which shows the sender a read receipt; "typing"
// (POST /v3/chats/{id}/typing) shows the typing indicator for about 90
// seconds or until the next message is sent.
func chatAction(ctx context.Context, config linqConfig, chatID, action string) error {
	if chatID == "" {
		return errors.New("no chat id")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, linqBaseURL+"/v3/chats/"+url.PathEscape(chatID)+"/"+action, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+config.apiKey)
	resp, err := linqHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach Linq: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return linqError(resp, raw)
	}
	return nil
}

// linqError turns a Linq error response into a message safe to show the agent.
func linqError(resp *http.Response, raw []byte) error {
	var parsed struct {
		Error struct {
			Code    any    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		TraceID string `json:"trace_id"`
	}
	msg := fmt.Sprintf("Linq refused the message (HTTP %d", resp.StatusCode)
	if json.Unmarshal(raw, &parsed) == nil && parsed.Error.Message != "" {
		if parsed.Error.Code != nil {
			msg += fmt.Sprintf(", code %v", parsed.Error.Code)
		}
		msg += "): " + parsed.Error.Message
	} else {
		msg += ")"
	}
	if retry := resp.Header.Get("Retry-After"); retry != "" {
		msg += "; retry after " + retry + " seconds"
	}
	if parsed.TraceID != "" {
		msg += " (trace " + parsed.TraceID + ")"
	}
	return errors.New(msg)
}
