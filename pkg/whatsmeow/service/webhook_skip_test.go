package whatsmeow_service

import (
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Every event name CallWebhook routes, plus one it does not.
var routedEvents = []string{
	"Message", "SendMessage", "Receipt", "Presence", "HistorySync", "ChatPresence", "Archive",
	"CallOffer", "CallAccept", "CallTerminate", "CallOfferNotice", "CallRelayLatency",
	"Connected", "PairSuccess", "TemporaryBan", "LoggedOut", "ConnectFailure", "Disconnected",
	"AccountReachoutTimelock", "PrivacySettings", "Blocklist",
	"LabelEdit", "LabelAssociationChat", "LabelAssociationMessage", "Contact", "PushName",
	"Picture", "UserAbout", "GroupInfo", "JoinedGroup",
	"NewsletterJoin", "NewsletterLeave", "NewsletterLiveUpdate", "NewsletterMuteChange",
	"QRCode", "QRTimeout", "QRSuccess",
	"PasskeyRequest", "PasskeyConfirmation", "PasskeyError", "PairError",
	"ButtonClick", "Template", "CloudAccountEvent", "CloudIdentityChanged", "Pin",
}

var subscriptionSets = []string{
	"", "ALL", "MESSAGE", "SEND_MESSAGE", "READ_RECEIPT", "GROUP", "NEWSLETTER", "GROUP,NEWSLETTER",
	"PRESENCE", "CHAT_PRESENCE", "CALL", "CONNECTION", "LABEL", "CONTACT", "PICTURE",
	"USER_ABOUT", "HISTORY_SYNC", "QRCODE", "PASSKEY", "BUTTON_CLICK", "TEMPLATE",
	"CLOUD_ACCOUNT", "IDENTITY", "MESSAGE,READ_RECEIPT,GROUP",
}

// The pre-check may only skip what CallWebhook would drop for every chat.
func TestWebhookMayWantNeverSkipsADeliverableEvent(t *testing.T) {
	chats := []string{"", "5511999990001@s.whatsapp.net", "1@lid", testGroup, "1@newsletter"}
	for _, events := range subscriptionSets {
		subs, _ := parseSubscriptions(events)
		for _, event := range routedEvents {
			if webhookMayWant(subs, event) {
				continue
			}
			for _, dataChat := range chats {
				for _, infoChat := range chats {
					if webhookWanted(subs, event, dataChat, infoChat) {
						t.Fatalf("events=%q: %s skipped but deliverable for data=%q info=%q", events, event, dataChat, infoChat)
					}
				}
			}
		}
	}
}

func TestParseSubscriptions(t *testing.T) {
	subs, discarded := parseSubscriptions("")
	if strings.Join(subs, ",") != "MESSAGE,SEND_MESSAGE" || discarded != nil {
		t.Fatalf("defaults: %v %v", subs, discarded)
	}
	subs, discarded = parseSubscriptions("MESSAGE,NOPE,MESSAGE,GROUP")
	if strings.Join(subs, ",") != "MESSAGE,GROUP" || strings.Join(discarded, ",") != "NOPE" {
		t.Fatalf("got %v, discarded %v", subs, discarded)
	}
}

func (h *eventHarness) dispatched(t *testing.T) bool {
	t.Helper()
	select {
	case <-h.svc.webhooks:
		return true
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

func TestDefaultSubscriptionsSkipReceiptsAndPresence(t *testing.T) {
	h := newEventHarness(t)
	h.cli.Instance.Events = ""

	h.cli.processEvent(receipt(t, types.ReceiptTypeDelivered, "A"))
	h.cli.processEvent(&events.Presence{From: mustJID(t, testContact)})
	if h.dispatched(t) {
		t.Fatal("an unsubscribed event was dispatched")
	}

	h.cli.processEvent(inbound(t, "MSG1", "hi"))
	if !h.dispatched(t) {
		t.Fatal("a message was not dispatched with default subscriptions")
	}
}

func TestGlobalQueuesStillGetUnsubscribedEvents(t *testing.T) {
	h := newEventHarness(t)
	h.cli.Instance.Events = ""
	h.cli.config.AmqpGlobalEnabled = true

	h.cli.processEvent(receipt(t, types.ReceiptTypeDelivered, "A"))
	if !h.dispatched(t) {
		t.Fatal("a receipt did not reach the global queues")
	}
	select {
	case <-h.svc.globals:
	case <-time.After(time.Second):
		t.Fatal("SendToGlobalQueues was not called")
	}
}

func TestGroupSubscriberStillGetsReceipts(t *testing.T) {
	h := newEventHarness(t)
	h.cli.Instance.Events = "GROUP"

	r := receipt(t, types.ReceiptTypeRead, "A")
	r.Chat = mustJID(t, testGroup)
	h.cli.processEvent(r)
	if !h.dispatched(t) {
		t.Fatal("a group receipt did not reach CallWebhook for a GROUP subscriber")
	}
}
