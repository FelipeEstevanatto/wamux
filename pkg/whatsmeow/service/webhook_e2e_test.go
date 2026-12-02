package whatsmeow_service

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"github.com/felipeestevanatto/wamux/pkg/config"
	webhook "github.com/felipeestevanatto/wamux/pkg/events/webhook"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	"github.com/felipeestevanatto/wamux/pkg/safemap"
	"github.com/felipeestevanatto/wamux/pkg/ssrf"
	"github.com/felipeestevanatto/wamux/pkg/webhooksign"
)

// End to end short of WhatsApp: an event goes through processEvent, the real
// CallWebhook routing and the real HTTP webhook producer, which signs it and
// posts it to a receiver. The receiver checks what an integration would.

type received struct {
	body      []byte
	signature string
}

// liveService is the harness service with CallWebhook going to the real one.
type liveService struct {
	*fakeService
	real *whatsmeowService
}

func (s liveService) CallWebhook(instance *instance_model.Instance, queue string, payload []byte) {
	s.real.CallWebhook(instance, queue, payload)
}

const e2eSigningKey = "e2e-signing-key"

func liveHarness(t *testing.T, events string) (*eventHarness, <-chan received) {
	t.Helper()
	got := make(chan received, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- received{body: body, signature: r.Header.Get(webhooksign.SignatureHeader)}
	}))
	t.Cleanup(srv.Close)

	h := newEventHarness(t)
	producer := webhook.NewWebhookProducer("", h.cli.loggerWrapper,
		webhook.WithGuard(ssrf.New(ssrf.WithAllowPrivateNetworks(true))))
	real := &whatsmeowService{
		config:            &config.Config{},
		loggerWrapper:     h.cli.loggerWrapper,
		webhookHmacKeys:   safemap.New[string](),
		rabbitmqProducer:  &recordingProducer{},
		natsProducer:      &recordingProducer{},
		websocketProducer: &recordingProducer{},
		webhookProducer:   producer,
	}
	real.SetWebhookHmacKey(testInstanceID, e2eSigningKey)
	h.cli.service = liveService{fakeService: h.svc, real: real}
	h.cli.Instance.Events = events
	h.cli.Instance.Webhook = srv.URL
	return h, got
}

func receive(t *testing.T, got <-chan received) map[string]any {
	t.Helper()
	select {
	case r := <-got:
		if !webhooksign.Verify([]byte(e2eSigningKey), r.body, r.signature) {
			t.Fatalf("signature does not verify for %s", r.body)
		}
		return delivery{payload: r.body}.event(t)
	case <-time.After(5 * time.Second):
		t.Fatal("no webhook delivery")
		return nil
	}
}

func noDelivery(t *testing.T, got <-chan received) {
	t.Helper()
	select {
	case r := <-got:
		t.Fatalf("unexpected delivery: %s", r.body)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWebhookE2ETextMessage(t *testing.T) {
	h, got := liveHarness(t, "")
	h.cli.processEvent(inbound(t, "MSG1", "hello"))

	e := receive(t, got)
	wantField(t, e, "Message", "event")
	wantField(t, e, testInstanceID, "instanceId")
	wantField(t, e, "hello", "data", "Message", "conversation")
	wantField(t, e, "MSG1", "data", "Info", "ID")
	wantField(t, e, false, "data", "Info", "IsNewsletterStatus")
	if field(e, "data", "RawMessage") != nil {
		t.Fatal("RawMessage leaked into the payload")
	}
}

func TestWebhookE2EReplyAndEdit(t *testing.T) {
	h, got := liveHarness(t, "")
	reply := inbound(t, "MSG2", "")
	reply.Message = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("reply"),
		ContextInfo: &waE2E.ContextInfo{
			StanzaID:      proto.String("MSG1"),
			QuotedMessage: &waE2E.Message{Conversation: proto.String("original")},
		},
	}}
	h.cli.processEvent(reply)
	e := receive(t, got)
	wantField(t, e, true, "data", "isQuoted")
	wantField(t, e, "MSG1", "data", "quoted", "stanzaID")
	wantField(t, e, "original", "data", "quoted", "quotedMessage", "conversation")

	edit := editOf(t, "MSG3", "MSG2", "fixed")
	h.cli.processEvent(edit)
	e = receive(t, got)
	wantField(t, e, true, "data", "IsEdit")
	wantField(t, e, "edit", "data", "messageType")
}

func TestWebhookE2EImageWithBase64(t *testing.T) {
	h, got := liveHarness(t, "")
	file := []byte("jpeg bytes")
	h.cli.config.WebhookFiles = true
	h.cli.mediaDownloader = mediaHarness(t, file).cli.mediaDownloader
	h.cli.processEvent(mediaMessage(t, &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption:       proto.String("a photo"),
		JPEGThumbnail: []byte("thumb"),
	}}))

	e := receive(t, got)
	wantField(t, e, "a photo", "data", "Message", "imageMessage", "caption")
	// Base64-only delivery has never set data.Message.mimetype (only stored
	// media does); the type is in imageMessage.mimetype when the sender set it.
	wantField(t, e, base64.StdEncoding.EncodeToString(file), "data", "Message", "base64")
	if field(e, "data", "Message", "imageMessage", "JPEGThumbnail") != nil {
		t.Fatal("thumbnail leaked into the payload")
	}
}

func TestWebhookE2ERoutingBySubscription(t *testing.T) {
	h, got := liveHarness(t, "GROUP")
	h.cli.processEvent(inbound(t, "MSG1", "direct"))
	noDelivery(t, got)

	h.cli.processEvent(inGroup(t, inbound(t, "MSG2", "in a group")))
	e := receive(t, got)
	wantField(t, e, "in a group", "data", "Message", "conversation")
	wantField(t, e, true, "data", "Info", "IsGroup")
}
