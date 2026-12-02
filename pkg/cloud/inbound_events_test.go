package cloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	cloud_model "github.com/felipeestevanatto/wamux/pkg/cloud/model"
)

// deliver signs and receives one webhook body carrying the given message or
// status JSON, and returns the events it emitted.
func deliver(t *testing.T, field, item string) []map[string]any {
	t.Helper()
	svc, _, srv := newCloudTestService(t, func(w http.ResponseWriter, r *http.Request) {})
	t.Cleanup(srv.Close)
	seedCloudCredentials(t, svc)
	sink := &recordingSink{}
	svc.events = sink
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"waba-1","changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"phone-1"},"contacts":[{"profile":{"name":"Ana"},"wa_id":"5511888888888"}],"` + field + `":[` + item + `]}}]}]}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write(body)
	if err := svc.ReceiveWebhook(body, "sha256="+hex.EncodeToString(mac.Sum(nil)), ""); err != nil {
		t.Fatalf("webhook: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	return sink.snapshot()
}

func now() string { return strconv.FormatInt(time.Now().Unix(), 10) }

func byName(events []map[string]any, name string) map[string]any {
	for _, e := range events {
		if e["event"] == name {
			return e
		}
	}
	return nil
}

func dig(v any, path ...string) any {
	for _, k := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func TestCloudButtonReplyCarriesItsIDAndEmitsButtonClick(t *testing.T) {
	events := deliver(t, "messages", `{"from":"5511888888888","id":"wamid.b","timestamp":"`+now()+`","type":"interactive",
		"context":{"from":"5511777777777","id":"wamid.menu"},
		"interactive":{"type":"button_reply","button_reply":{"id":"plan_pro","title":"Pro"}}}`)

	msg := byName(events, "Message")
	if msg == nil {
		t.Fatalf("no Message event: %v", events)
	}
	if dig(msg, "data", "reply", "id") != "plan_pro" || dig(msg, "data", "reply", "type") != "buttons_response" {
		t.Fatalf("reply = %v", dig(msg, "data", "reply"))
	}
	if dig(msg, "data", "quoted", "stanzaID") != "wamid.menu" || dig(msg, "data", "isQuoted") != true {
		t.Fatalf("quoted = %v", dig(msg, "data", "quoted"))
	}
	if dig(msg, "data", "cloudMessage", "interactive", "button_reply", "id") != "plan_pro" {
		t.Fatal("the raw Meta message is missing")
	}

	click := byName(events, "ButtonClick")
	if click == nil || dig(click, "data", "buttonId") != "plan_pro" || dig(click, "data", "phone") != "5511888888888" {
		t.Fatalf("ButtonClick = %v", click)
	}
}

func TestCloudMessageHasWhatsmeowKeysAndLocation(t *testing.T) {
	events := deliver(t, "messages", `{"from":"5511888888888","id":"wamid.l","timestamp":"`+now()+`","type":"location",
		"location":{"latitude":-23.5505,"longitude":-46.6333,"name":"Praça da Sé","address":"São Paulo"}}`)
	msg := byName(events, "Message")
	if dig(msg, "data", "Info", "Chat") != "5511888888888@s.whatsapp.net" || dig(msg, "data", "Info", "ID") != "wamid.l" {
		t.Fatalf("Info = %v", dig(msg, "data", "Info"))
	}
	if dig(msg, "data", "Info", "PushName") != "Ana" {
		t.Fatalf("PushName = %v", dig(msg, "data", "Info", "PushName"))
	}
	if dig(msg, "data", "Message", "locationMessage", "degreesLatitude") != -23.5505 {
		t.Fatalf("location = %v", dig(msg, "data", "Message"))
	}
	// The keys integrations already read stay.
	if dig(msg, "data", "message", "conversation") != "Praça da Sé" || dig(msg, "data", "key", "id") != "wamid.l" {
		t.Fatalf("existing keys changed: %v", msg["data"])
	}
	if byName(events, "ButtonClick") != nil {
		t.Fatal("a location is not a button click")
	}
}

func TestCloudUnmodelledTypesKeepTheirContent(t *testing.T) {
	events := deliver(t, "messages", `{"from":"5511888888888","id":"wamid.c","timestamp":"`+now()+`","type":"contacts",
		"contacts":[{"name":{"formatted_name":"Bia"},"phones":[{"phone":"+55 11 90000-0000"}]}]}`)
	msg := byName(events, "Message")
	raw, _ := dig(msg, "data", "cloudMessage", "contacts").([]any)
	if len(raw) != 1 || dig(raw[0], "name", "formatted_name") != "Bia" {
		t.Fatalf("contacts = %v", dig(msg, "data", "cloudMessage"))
	}
}

func TestCloudReceiptHasWhatsmeowKeys(t *testing.T) {
	events := deliver(t, "statuses", `{"id":"wamid.s","status":"read","timestamp":"`+now()+`","recipient_id":"5511888888888"}`)
	r := byName(events, "Receipt")
	if r == nil {
		t.Fatalf("no Receipt: %v", events)
	}
	ids, _ := dig(r, "data", "MessageIDs").([]any)
	if len(ids) != 1 || ids[0] != "wamid.s" || dig(r, "data", "Type") != "read" ||
		dig(r, "data", "Chat") != "5511888888888@s.whatsapp.net" {
		t.Fatalf("receipt = %v", r["data"])
	}
	if dig(r, "data", "status") == nil {
		t.Fatal("the existing status key is gone")
	}
}

func TestStatusReportsEnabledOptInFeatures(t *testing.T) {
	svc, cfg, srv := newCloudTestService(t, func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()
	creds := &cloud_model.Credentials{InstanceID: "i"}

	off := svc.statusFrom(creds)
	offCaps := off.Capabilities.(channel.Capabilities)
	if offCaps.Groups || off.CapabilityNotes.(map[string]string)["groups"] == "" {
		t.Fatalf("groups off: caps=%+v notes=%v", offCaps, off.CapabilityNotes)
	}

	cfg.CloudGroupsEnabled, cfg.CloudCallingEnabled = true, true
	on := svc.statusFrom(creds)
	notes := on.CapabilityNotes.(map[string]string)
	caps := on.Capabilities.(channel.Capabilities)
	if !caps.Groups || !caps.Calls || caps.Flows {
		t.Fatalf("caps = %+v", caps)
	}
	if _, ok := notes["groups"]; ok {
		t.Fatalf("an enabled feature still has a note: %v", notes)
	}
	if notes["calls"] == "" {
		t.Fatal("calls should say media needs TURN/SFU")
	}
}
