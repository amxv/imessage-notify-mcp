package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Inbound replies: Linq posts every message the user sends to the line to
// /linq/webhook, and the server forwards the ones from the configured recipient
// to the user's ChatGPT dot through dm-dot's REST API (POST /v1/messages).

// webhookTolerance is how far a webhook timestamp may be from now (replay window).
const webhookTolerance = 5 * time.Minute

// dotMessageLimit stays under dm-dot's 16,384-byte message limit.
const dotMessageLimit = 16000

// quoteLimit caps the quoted text of a swipe reply, in bytes.
const quoteLimit = 2000

// dotHTTP stays under Linq's 10-second webhook timeout.
var dotHTTP = &http.Client{Timeout: 8 * time.Second}

var now = time.Now

type inboundConfig struct {
	linq   linqConfig
	secret []byte
	dotURL string
	dotKey string
}

// inboundConfigFromEnv reads the send configuration plus LINQ_WEBHOOK_SECRET,
// DM_DOT_API_URL and DM_DOT_REST_API_KEY.
func inboundConfigFromEnv() (inboundConfig, error) {
	linq, err := linqConfigFromEnv()
	if err != nil {
		return inboundConfig{}, err
	}
	rawSecret := strings.TrimPrefix(strings.TrimSpace(os.Getenv("LINQ_WEBHOOK_SECRET")), "whsec_")
	secret, err := base64.StdEncoding.DecodeString(rawSecret)
	if rawSecret == "" || err != nil {
		return inboundConfig{}, errors.New("LINQ_WEBHOOK_SECRET is missing or not a whsec_ signing secret")
	}
	config := inboundConfig{
		linq:   linq,
		secret: secret,
		dotURL: strings.TrimRight(strings.TrimSpace(os.Getenv("DM_DOT_API_URL")), "/"),
		dotKey: strings.TrimSpace(os.Getenv("DM_DOT_REST_API_KEY")),
	}
	if !strings.HasPrefix(config.dotURL, "https://") || config.dotKey == "" {
		return inboundConfig{}, errors.New("DM_DOT_API_URL (https) or DM_DOT_REST_API_KEY is missing")
	}
	return config, nil
}

type webhookEvent struct {
	EventType string `json:"event_type"`
	EventID   string `json:"event_id"`
	Data      struct {
		ID        string `json:"id"`
		Direction string `json:"direction"`
		Chat      struct {
			ID      string `json:"id"`
			IsGroup bool   `json:"is_group"`
		} `json:"chat"`
		SenderHandle struct {
			Handle string `json:"handle"`
			IsMe   bool   `json:"is_me"`
		} `json:"sender_handle"`
		Parts   []linqPart `json:"parts"`
		ReplyTo *struct {
			MessageID string `json:"message_id"`
			PartIndex int    `json:"part_index"`
		} `json:"reply_to"`
	} `json:"data"`
}

// linqWebhook verifies a Linq webhook and forwards the user's messages to the dot.
// It answers 2xx for events it ignores, 401 for a bad signature, 503 while
// unconfigured and 502 when dm-dot fails, so Linq retries (for up to an hour)
// only what may still succeed.
func linqWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	config, err := inboundConfigFromEnv()
	if err != nil {
		log.Printf("linq webhook: %v", err)
		http.Error(w, "inbound replies not configured", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(body) > 1<<20 {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if err := verifyWebhook(config.secret, r.Header, body, now()); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	var event webhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "bad event", http.StatusBadRequest)
		return
	}
	if !fromOwner(event, config.linq.recipient) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	message := dotMessage(r.Context(), config.linq, event)
	if err := sendToDot(r.Context(), config, message); err != nil {
		log.Printf("linq webhook: forwarding Linq message %s: %v", event.Data.ID, err)
		var permanent permanentError
		if errors.As(err, &permanent) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, "could not reach the dot", http.StatusBadGateway)
		return
	}
	// The dot has it: show the user a read receipt, then the typing indicator
	// while the dot works on an answer (sending the answer clears it). Both are
	// cosmetic, so failures are logged and the webhook still succeeds.
	for _, action := range []string{"read", "typing"} {
		if err := chatAction(r.Context(), config.linq, event.Data.Chat.ID, action); err != nil {
			log.Printf("linq webhook: chat %s: %v", action, err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// verifyWebhook checks a Standard Webhooks signature: base64 HMAC-SHA256 of
// "{webhook-id}.{webhook-timestamp}.{body}" under the decoded whsec_ secret.
func verifyWebhook(secret []byte, header http.Header, body []byte, at time.Time) error {
	id, stamp, signatures := header.Get("webhook-id"), header.Get("webhook-timestamp"), header.Get("webhook-signature")
	if id == "" || stamp == "" || signatures == "" {
		return errors.New("missing signature headers")
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return errors.New("bad timestamp")
	}
	if age := at.Sub(time.Unix(seconds, 0)); age > webhookTolerance || age < -webhookTolerance {
		return errors.New("timestamp outside the replay window")
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(id + "." + stamp + "."))
	mac.Write(body)
	expected := mac.Sum(nil)
	for _, candidate := range strings.Fields(signatures) {
		encoded, ok := strings.CutPrefix(candidate, "v1,")
		if !ok {
			continue
		}
		if got, err := base64.StdEncoding.DecodeString(encoded); err == nil && hmac.Equal(got, expected) {
			return nil
		}
	}
	return errors.New("no matching signature")
}

// fromOwner reports whether the event is a direct message from the configured
// recipient. Anyone can text the line; only the owner reaches the dot.
func fromOwner(event webhookEvent, recipient string) bool {
	data := event.Data
	return event.EventType == "message.received" && data.Direction == "inbound" && !data.Chat.IsGroup &&
		!data.SenderHandle.IsMe && strings.EqualFold(data.SenderHandle.Handle, recipient)
}

// dotMessage writes what the dot receives: the user's message, the message a
// swipe reply quotes, and how to answer in the same thread.
func dotMessage(ctx context.Context, config linqConfig, event webhookEvent) string {
	data := event.Data
	var tail strings.Builder
	if reply := data.ReplyTo; reply != nil && reply.MessageID != "" {
		quote, quoted, err := quotedPart(ctx, config, reply.MessageID, reply.PartIndex)
		switch {
		case err != nil:
			fmt.Fprintf(&tail, "\n\nIt is a swipe reply to Linq message %s, which could not be read.", reply.MessageID)
		default:
			who := "a message sent to them through send_imessage"
			if !quoted.IsFromMe {
				who = "one of their own earlier messages"
			}
			fmt.Fprintf(&tail, "\n\nIt is a swipe reply to %s:\n%s", who, blockquote(truncate(quote, quoteLimit)))
		}
	}
	fmt.Fprintf(&tail, "\n\nAnswer with the send_imessage tool. To reply in this thread, quoting their message, set reply_to to %q.", data.ID)
	head := "The user sent you this on iMessage:\n\n"
	text := truncate(partsText(data.Parts), dotMessageLimit-len(head)-tail.Len())
	return head + text + tail.String()
}

// quotedPart reads the part of the message a swipe reply points at.
func quotedPart(ctx context.Context, config linqConfig, id string, index int) (string, linqMessage, error) {
	msg, err := getMessage(ctx, config, id)
	if err != nil {
		return "", linqMessage{}, err
	}
	if index >= 0 && index < len(msg.Parts) {
		return partsText(msg.Parts[index : index+1]), msg, nil
	}
	return partsText(msg.Parts), msg, nil
}

// partsText renders message parts as text; attachments become labelled links.
func partsText(parts []linqPart) string {
	var lines []string
	for _, part := range parts {
		switch part.Type {
		case "text", "link":
			if part.Value != "" {
				lines = append(lines, part.Value)
			}
		case "media":
			label := part.Filename
			if label == "" {
				label = part.MimeType
			}
			lines = append(lines, fmt.Sprintf("[attachment %s: %s]", label, part.URL))
		}
	}
	if len(lines) == 0 {
		return "(no text)"
	}
	return strings.Join(lines, "\n")
}

func blockquote(text string) string {
	return "> " + strings.ReplaceAll(text, "\n", "\n> ")
}

// truncate cuts text to at most limit bytes on a rune boundary.
func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	const mark = " [cut]"
	cut := limit - len(mark)
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:max(cut, 0)] + mark
}

// permanentError is a dm-dot refusal that a retry cannot fix.
type permanentError struct{ error }

// sendToDot posts the message to dm-dot's REST API.
func sendToDot(ctx context.Context, config inboundConfig, message string) error {
	body, err := json.Marshal(map[string]string{"message": message})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.dotURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+config.dotKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := dotHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach dm-dot: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return nil
	}
	var parsed struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&parsed)
	err = fmt.Errorf("dm-dot answered HTTP %d %s", resp.StatusCode, parsed.Error.Code)
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusRequestEntityTooLarge {
		return permanentError{err}
	}
	return err
}
