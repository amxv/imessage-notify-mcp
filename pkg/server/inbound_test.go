package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

var testWebhookKey = []byte("test-webhook-signing-key-bytes!!")

const testDotKey = "dot-rest-key-do-not-leak"

// fakeDot stands in for dm-dot's REST API and records forwarded messages.
type fakeDot struct {
	messages []string
	status   int
}

func newInbound(t *testing.T) (*fakeLinq, *fakeDot) {
	t.Helper()
	linq := newFakeLinq(t)
	dot := &fakeDot{status: http.StatusAccepted}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer "+testDotKey {
			t.Errorf("unexpected dm-dot request %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Message string `json:"message"`
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("dm-dot body is not JSON: %s", raw)
		}
		dot.messages = append(dot.messages, body.Message)
		w.WriteHeader(dot.status)
		_, _ = io.WriteString(w, `{"status":"accepted","event_id":"evt_1"}`)
	}))
	// dm-dot requires https; the TLS test server's client trusts its certificate.
	server.Close()
	server = httptest.NewTLSServer(server.Config.Handler)
	previous := dotHTTP
	dotHTTP = server.Client()
	t.Cleanup(func() { server.Close(); dotHTTP = previous })
	t.Setenv("LINQ_WEBHOOK_SECRET", "whsec_"+base64.StdEncoding.EncodeToString(testWebhookKey))
	t.Setenv("DM_DOT_API_URL", server.URL)
	t.Setenv("DM_DOT_REST_API_KEY", testDotKey)
	return linq, dot
}

func receivedEvent(sender, text string, replyTo string) string {
	data := map[string]any{
		"id":            "11111111-2222-3333-4444-555555555555",
		"direction":     "inbound",
		"chat":          map[string]any{"id": "chat-1", "is_group": false},
		"sender_handle": map[string]any{"handle": sender, "is_me": false},
		"parts":         []any{map[string]any{"type": "text", "value": text}},
	}
	if replyTo != "" {
		data["reply_to"] = map[string]any{"message_id": replyTo, "part_index": 0}
	}
	raw, _ := json.Marshal(map[string]any{"event_type": "message.received", "event_id": "e1", "data": data})
	return string(raw)
}

func signedRequest(body string, at time.Time, key []byte) *http.Request {
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("msg_1." + stamp + "." + body))
	req := httptest.NewRequest(http.MethodPost, "/api/mcp?route=linq-webhook", strings.NewReader(body))
	req.Header.Set("webhook-id", "msg_1")
	req.Header.Set("webhook-timestamp", stamp)
	req.Header.Set("webhook-signature", "v1,bm90LWl0 v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return req
}

func serve(req *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	Handler().ServeHTTP(recorder, req)
	return recorder
}

func TestWebhookForwardsOwnerMessageToDot(t *testing.T) {
	linq, dot := newInbound(t)
	got := serve(signedRequest(receivedEvent(testRecipient, "On my way", ""), time.Now(), testWebhookKey))
	if got.Code != http.StatusNoContent || len(dot.messages) != 1 {
		t.Fatalf("expected one forward, got %d %v: %s", got.Code, dot.messages, got.Body.String())
	}
	msg := dot.messages[0]
	if strings.Join(linq.marked, ",") != "chat-1/read,chat-1/typing" {
		t.Fatalf("expected read then typing after forwarding, got %v", linq.marked)
	}
	if !strings.Contains(msg, "On my way") || !strings.Contains(msg, `set reply_to to "11111111-2222-3333-4444-555555555555"`) || strings.Contains(msg, "swipe reply") {
		t.Fatalf("unexpected dot message: %s", msg)
	}
}

func TestWebhookQuotesSwipeReplies(t *testing.T) {
	linq, dot := newInbound(t)
	linq.readBody = `{"id":"q1","is_from_me":true,"parts":[{"type":"text","value":"Deploy done.\nShip it?"}]}`
	got := serve(signedRequest(receivedEvent(testRecipient, "yes", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"), time.Now(), testWebhookKey))
	if got.Code != http.StatusNoContent || len(dot.messages) != 1 {
		t.Fatalf("expected one forward, got %d", got.Code)
	}
	if want := "swipe reply to a message sent to them through send_imessage:\n> Deploy done.\n> Ship it?"; !strings.Contains(dot.messages[0], want) {
		t.Fatalf("missing quote %q in: %s", want, dot.messages[0])
	}
}

func TestWebhookKeepsReplyWhenQuoteCannotBeRead(t *testing.T) {
	_, dot := newInbound(t)
	got := serve(signedRequest(receivedEvent(testRecipient, "yes", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"), time.Now(), testWebhookKey))
	if got.Code != http.StatusNoContent || len(dot.messages) != 1 || !strings.Contains(dot.messages[0], "could not be read") {
		t.Fatalf("unexpected: %d %v", got.Code, dot.messages)
	}
}

func TestWebhookRejectsBadSignatures(t *testing.T) {
	_, dot := newInbound(t)
	body := receivedEvent(testRecipient, "hi", "")
	for name, req := range map[string]*http.Request{
		"wrong key": signedRequest(body, time.Now(), []byte("another-key")),
		"stale":     signedRequest(body, time.Now().Add(-10*time.Minute), testWebhookKey),
		"unsigned":  httptest.NewRequest(http.MethodPost, "/linq/webhook", strings.NewReader(body)),
	} {
		if got := serve(req); got.Code != http.StatusUnauthorized {
			t.Errorf("%s: expected 401, got %d", name, got.Code)
		}
	}
	if len(dot.messages) != 0 {
		t.Fatalf("forwarded an unverified webhook: %v", dot.messages)
	}
}

func TestWebhookIgnoresOtherSendersAndEvents(t *testing.T) {
	_, dot := newInbound(t)
	other := receivedEvent("+14155559999", "hi", "")
	sent := strings.Replace(receivedEvent(testRecipient, "hi", ""), "message.received", "message.sent", 1)
	for _, body := range []string{other, sent} {
		if got := serve(signedRequest(body, time.Now(), testWebhookKey)); got.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", got.Code)
		}
	}
	if len(dot.messages) != 0 {
		t.Fatalf("forwarded a message that is not from the owner: %v", dot.messages)
	}
}

func TestWebhookAsksLinqToRetryWhenDotFails(t *testing.T) {
	linq, dot := newInbound(t)
	dot.status = http.StatusConflict
	if got := serve(signedRequest(receivedEvent(testRecipient, "hi", ""), time.Now(), testWebhookKey)); got.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", got.Code)
	}
	if len(linq.marked) != 0 {
		t.Fatal("marked read although the dot never got the message")
	}
	if strings.Contains(dot.messages[0], testDotKey) {
		t.Fatal("leaked the dm-dot key")
	}
}

func TestWebhookFailsClosedWithoutConfiguration(t *testing.T) {
	newInbound(t)
	t.Setenv("LINQ_WEBHOOK_SECRET", "")
	if got := serve(signedRequest(receivedEvent(testRecipient, "hi", ""), time.Now(), testWebhookKey)); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", got.Code)
	}
}

func TestTruncateKeepsRunesWhole(t *testing.T) {
	got := truncate(strings.Repeat("é", 20), 15)
	if len(got) > 15 || !strings.HasSuffix(got, " [cut]") || !strings.HasPrefix(got, "éééé") {
		t.Fatalf("bad truncate: %q", got)
	}
}
