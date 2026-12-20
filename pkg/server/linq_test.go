package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testLinqKey   = "linq-test-key-do-not-leak"
	testRecipient = "+14155550123"
)

// fakeLinq stands in for the Linq Partner API and records what it was sent.
type fakeLinq struct {
	calls    atomic.Int32
	reads    atomic.Int32
	readBody string
	marked   []string // chat ids marked read
	last     map[string]any
	status   int
	body     string
	header   map[string]string
}

func newFakeLinq(t *testing.T) *fakeLinq {
	t.Helper()
	fake := &fakeLinq{status: http.StatusAccepted, body: `{"chat_id":"c1","service":"iMessage","message":{"id":"m1","service":"iMessage"}}`}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v3/messages/") {
			fake.reads.Add(1)
			if r.Header.Get("Authorization") != "Bearer "+testLinqKey {
				t.Errorf("unexpected auth on message read")
			}
			if fake.readBody == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = io.WriteString(w, fake.readBody)
			return
		}
		if chat, ok := strings.CutPrefix(r.URL.Path, "/v3/chats/"); ok && r.Method == http.MethodPost && strings.HasSuffix(chat, "/read") {
			fake.marked = append(fake.marked, strings.TrimSuffix(chat, "/read"))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		fake.calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v3/messages" || r.Header.Get("Authorization") != "Bearer "+testLinqKey {
			t.Errorf("unexpected Linq request %s %s auth=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		raw, _ := io.ReadAll(r.Body)
		fake.last = nil
		if err := json.Unmarshal(raw, &fake.last); err != nil {
			t.Errorf("Linq body is not JSON: %s", raw)
		}
		for k, v := range fake.header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(fake.status)
		_, _ = io.WriteString(w, fake.body)
	}))
	previous, previousChecks := linqBaseURL, settleChecks
	linqBaseURL, settleChecks = server.URL, []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { server.Close(); linqBaseURL, settleChecks = previous, previousChecks })
	t.Setenv("LINQ_API_KEY", testLinqKey)
	t.Setenv("IMESSAGE_RECIPIENT", testRecipient)
	return fake
}

type toolResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

// callSend calls send_imessage through the authenticated HTTP handler.
func callSend(t *testing.T, args map[string]any) (toolResult, string) {
	t.Helper()
	params, _ := json.Marshal(map[string]any{"name": "send_imessage", "arguments": args})
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + string(params) + `}`
	req := authorized(httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	recorder := httptest.NewRecorder()
	Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Result *toolResult `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v: %s", err, recorder.Body.String())
	}
	if response.Error != nil {
		return toolResult{IsError: true, Content: []struct {
			Text string `json:"text"`
		}{{Text: response.Error.Message}}}, recorder.Body.String()
	}
	return *response.Result, recorder.Body.String()
}

func TestSendIMessageSendsToConfiguredRecipient(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	result, raw := callSend(t, map[string]any{"text": "Build finished ✅"})
	if result.IsError || !strings.Contains(raw, "Sent to the user over iMessage (Linq message m1)") {
		t.Fatalf("unexpected result: %s", raw)
	}
	to, _ := fake.last["to"].([]any)
	parts := fake.last["message"].(map[string]any)["parts"].([]any)
	part := parts[0].(map[string]any)
	service := fake.last["message"].(map[string]any)["preferred_service"]
	if len(to) != 1 || to[0] != testRecipient || len(parts) != 1 || part["type"] != "text" || part["value"] != "Build finished ✅" || service != "iMessage" {
		t.Fatalf("unexpected Linq body: %v", fake.last)
	}
}

func TestSendIMessageReportsSettledService(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	// Linq answers the send with iMessage, then revises the message to SMS.
	fake.readBody = `{"id":"m1","service":"SMS","delivery_status":"sent"}`
	result, raw := callSend(t, map[string]any{"text": "hi"})
	want := "Sent to the user over SMS (Linq message m1, status sent). Linq sent it over SMS instead of iMessage; tell the user."
	if result.IsError || result.Content[0].Text != want || fake.reads.Load() != 2 {
		t.Fatalf("expected the settled SMS service after two reads (%d): %s", fake.reads.Load(), raw)
	}
}

func TestSendIMessageReportsFailedDelivery(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	fake.readBody = `{"id":"m1","service":"iMessage","delivery_status":"failed"}`
	result, raw := callSend(t, map[string]any{"text": "hi"})
	if !result.IsError || !strings.Contains(raw, "could not deliver the message over iMessage") {
		t.Fatalf("expected a delivery failure: %s", raw)
	}
}

func TestSendIMessageStopsReadingOnceDelivered(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	fake.readBody = `{"id":"m1","service":"iMessage","delivery_status":"delivered"}`
	result, raw := callSend(t, map[string]any{"text": "hi"})
	if result.IsError || result.Content[0].Text != "Sent to the user over iMessage (Linq message m1, status delivered)." || fake.reads.Load() != 1 {
		t.Fatalf("unexpected result after %d reads: %s", fake.reads.Load(), raw)
	}
}

func TestSendIMessageKeepsSendTimeServiceWhenReadFails(t *testing.T) {
	testIssuer(t)
	newFakeLinq(t) // message reads return 404
	result, raw := callSend(t, map[string]any{"text": "hi"})
	if result.IsError || result.Content[0].Text != "Sent to the user over iMessage (Linq message m1)." {
		t.Fatalf("unexpected result: %s", raw)
	}
}

func TestSendIMessageValidatesLength(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	emoji := "😀" // two UTF-16 code units, like Linq counts it
	for name, test := range map[string]struct {
		text string
		ok   bool
	}{
		"at limit":         {strings.Repeat("a", maxTextLength), true},
		"emoji at limit":   {strings.Repeat(emoji, maxTextLength/2), true},
		"over limit":       {strings.Repeat("a", maxTextLength+1), false},
		"emoji over limit": {strings.Repeat(emoji, maxTextLength/2+1), false},
		"empty":            {"", false},
		"only whitespace":  {" \n\t ", false},
	} {
		t.Run(name, func(t *testing.T) {
			before := fake.calls.Load()
			result, raw := callSend(t, map[string]any{"text": test.text})
			sent := fake.calls.Load() != before
			if result.IsError == test.ok || sent != test.ok {
				t.Fatalf("ok=%v: isError=%v sent=%v: %.300s", test.ok, result.IsError, sent, raw)
			}
		})
	}
}

func TestSendIMessageRejectsRecipientArgument(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	result, _ := callSend(t, map[string]any{"text": "hi", "to": "+15555550000"})
	if !result.IsError || fake.calls.Load() != 0 {
		t.Fatalf("a recipient argument must be refused, got %+v", result)
	}
}

func TestSendIMessageRequiresLinqConfiguration(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	for _, env := range []map[string]string{
		{"LINQ_API_KEY": ""},
		{"IMESSAGE_RECIPIENT": ""},
		{"IMESSAGE_RECIPIENT": "4155550123"},
	} {
		for k, v := range env {
			t.Setenv(k, v)
		}
		result, raw := callSend(t, map[string]any{"text": "hi"})
		if !result.IsError || !strings.Contains(raw, "IMESSAGE_RECIPIENT") {
			t.Fatalf("expected a configuration error for %v: %s", env, raw)
		}
		t.Setenv("LINQ_API_KEY", testLinqKey)
		t.Setenv("IMESSAGE_RECIPIENT", testRecipient)
	}
	if fake.calls.Load() != 0 {
		t.Fatal("nothing may be sent without configuration")
	}
}

func TestSendIMessageSurfacesLinqErrorsWithoutTheKey(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	fake.status = http.StatusTooManyRequests
	fake.header = map[string]string{"Retry-After": "30"}
	fake.body = `{"success":false,"error":{"status":429,"code":1007,"message":"Rate limit exceeded","doc_url":"x"},"trace_id":"trace_1"}`
	result, raw := callSend(t, map[string]any{"text": "hi"})
	want := "Linq refused the message (HTTP 429, code 1007): Rate limit exceeded; retry after 30 seconds (trace trace_1)"
	if !result.IsError || result.Content[0].Text != want {
		t.Fatalf("unexpected error result: %s", raw)
	}
	if strings.Contains(raw, testLinqKey) {
		t.Fatal("the Linq API key leaked into the tool result")
	}
}

func TestSendIMessageRepliesInThread(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	if result, raw := callSend(t, map[string]any{"text": "On it", "reply_to": id}); result.IsError {
		t.Fatalf("unexpected error: %s", raw)
	}
	reply, _ := fake.last["message"].(map[string]any)["reply_to"].(map[string]any)
	if reply["message_id"] != id {
		t.Fatalf("reply_to not sent: %v", fake.last)
	}
}

func TestSendIMessageRejectsBadReplyTo(t *testing.T) {
	testIssuer(t)
	fake := newFakeLinq(t)
	if result, _ := callSend(t, map[string]any{"text": "On it", "reply_to": "not-an-id"}); !result.IsError {
		t.Fatal("expected an error for a malformed reply_to")
	}
	if fake.calls.Load() != 0 {
		t.Fatal("sent despite a malformed reply_to")
	}
}
