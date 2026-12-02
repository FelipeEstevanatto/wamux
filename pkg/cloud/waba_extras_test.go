package cloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	cloud_model "github.com/felipeestevanatto/wamux/pkg/cloud/model"
	"github.com/felipeestevanatto/wamux/pkg/config"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	message_model "github.com/felipeestevanatto/wamux/pkg/message/model"
	message_repository "github.com/felipeestevanatto/wamux/pkg/message/repository"
)

// graphCall is one request the fake Graph server received.
type graphCall struct {
	Method, Path, Query string
	Header              http.Header
	Body                []byte
}

// fakeGraph answers Graph calls by path suffix and records them.
type fakeGraph struct {
	mu      sync.Mutex
	calls   []graphCall
	answers map[string]string // "METHOD path-suffix" -> JSON body
	// answer, when set, is asked first and can depend on the whole request.
	answer func(r *http.Request) (string, bool)
}

func (f *fakeGraph) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, graphCall{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), body})
	f.mu.Unlock()
	if f.answer != nil {
		if body, ok := f.answer(r); ok {
			_, _ = w.Write([]byte(body))
			return
		}
	}
	for key, answer := range f.answers {
		method, suffix, _ := strings.Cut(key, " ")
		if r.Method == method && strings.HasSuffix(r.URL.Path, suffix) {
			_, _ = w.Write([]byte(answer))
			return
		}
	}
	http.NotFound(w, r)
}

func (f *fakeGraph) find(method, suffix string) []graphCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []graphCall
	for _, c := range f.calls {
		if c.Method == method && strings.HasSuffix(c.Path, suffix) {
			out = append(out, c)
		}
	}
	return out
}

func bodyOf(t *testing.T, c graphCall) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(c.Body, &m); err != nil {
		t.Fatalf("body %s: %v", c.Body, err)
	}
	return m
}

// memoryMessages is the history store the tests need: the real repository
// runs Postgres-only SQL.
type memoryMessages struct {
	message_repository.MessageRepository
	mu   sync.Mutex
	rows map[string]message_model.Message
}

func newMemoryMessages() *memoryMessages {
	return &memoryMessages{rows: map[string]message_model.Message{}}
}

func (m *memoryMessages) InsertMessage(row message_model.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.rows[row.InstanceId+"|"+row.MessageID]; ok && row.ChatJid == "" {
		old.Status = row.Status // a status update
		m.rows[row.InstanceId+"|"+row.MessageID] = old
		return nil
	}
	m.rows[row.InstanceId+"|"+row.MessageID] = row
	return nil
}

func (m *memoryMessages) InsertHistoryMessages(rows []message_model.Message) (message_repository.HistoryInsertReport, error) {
	for _, r := range rows {
		_ = m.InsertMessage(r)
	}
	return message_repository.HistoryInsertReport{Total: len(rows), Inserted: len(rows)}, nil
}

func (m *memoryMessages) MarkMessageDeleted(row message_model.Message, _ []string, _ bool) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := row.InstanceId + "|" + row.MessageID
	old, ok := m.rows[key]
	if !ok {
		return false, nil
	}
	old.TextContent, old.MessageType = "", "deleted"
	m.rows[key] = old
	return true, nil
}

func (m *memoryMessages) GetMessageByIDForInstance(instanceID, id string) (*message_model.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.rows[instanceID+"|"+id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &row, nil
}

// newWABAService is newCloudTestService with a message history store, so tests
// can check what was persisted.
func newWABAService(t *testing.T, graph *fakeGraph) (*Service, *instance_model.Instance, message_repository.MessageRepository, *recordingSink, *config.Config) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/cloud.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&cloud_model.App{}, &cloud_model.Credentials{}, &cloud_model.Contact{},
		&cloud_model.Template{}, &cloud_model.ChatWindow{}, &cloud_model.WebhookEvent{},
		&cloud_model.MediaJob{}, &cloud_model.StatusEvent{}, &cloud_model.AccountEvent{},
		&cloud_model.UserPreference{}, &cloud_model.ContactIdentity{}, &cloud_model.IdentityEvent{},
		&cloud_model.RateBucket{}, &message_model.Message{},
	); err != nil {
		t.Fatal(err)
	}
	if graph == nil {
		graph = &fakeGraph{}
	}
	srv := httptest.NewServer(http.HandlerFunc(graph.handler))
	t.Cleanup(srv.Close)
	cfg := &config.Config{
		DataEncryptionKey:    []byte("01234567890123456789012345678901"),
		CloudAPIGraphBaseURL: srv.URL, CloudAPIGraphVersion: "v27.0",
		CloudAPIWindowHours: 24, CloudAPIRPS: 1000, CloudAPIMaxMediaBytes: 10 << 20,
	}
	messages := newMemoryMessages()
	svc := NewService(NewRepository(db), NewClient(cfg, nil), cfg, nil, messages, nil, nil, nil)
	if err := svc.SaveApp("app-1", "secret", "verify", "v27.0"); err != nil {
		t.Fatal(err)
	}
	inst := seedCloudCredentials(t, svc)
	sink := &recordingSink{}
	svc.events = sink
	return svc, inst, messages, sink, cfg
}

// receive signs and delivers one webhook change.
func receive(t *testing.T, svc *Service, field, value string) {
	t.Helper()
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"waba-1","changes":[{"field":"` + field + `","value":` + value + `}]}]}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write(body)
	if err := svc.ReceiveWebhook(body, "sha256="+hex.EncodeToString(mac.Sum(nil)), ""); err != nil {
		t.Fatalf("webhook: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
}

const meta = `"messaging_product":"whatsapp","metadata":{"display_phone_number":"15550001111","phone_number_id":"phone-1"}`

// ---- groups ----------------------------------------------------------------

func TestGroupMessageStaysInTheGroupAndOpensNoWindow(t *testing.T) {
	svc, inst, messages, sink, _ := newWABAService(t, nil)
	receive(t, svc, "messages", `{`+meta+`,"contacts":[{"profile":{"name":"Ana"},"wa_id":"5511888888888","user_id":"US.1"}],
		"messages":[{"from":"5511888888888","from_user_id":"US.1","group_id":"GROUP-42","id":"wamid.g","timestamp":"`+now()+`","type":"text","text":{"body":"hi team"}}]}`)

	msg := byName(sink.snapshot(), "Message")
	if dig(msg, "data", "Info", "Chat") != "GROUP-42" || dig(msg, "data", "Info", "IsGroup") != true ||
		dig(msg, "data", "Info", "Sender") != "5511888888888@s.whatsapp.net" || dig(msg, "data", "key", "participant") != "5511888888888@s.whatsapp.net" {
		t.Fatalf("event = %v", msg["data"])
	}
	row, err := messages.GetMessageByIDForInstance(inst.Id, "wamid.g")
	if err != nil || row.ChatJid != "GROUP-42" || row.SenderJid != "5511888888888@s.whatsapp.net" {
		t.Fatalf("stored = %+v, %v", row, err)
	}
	if w, err := svc.repo.GetWindow(inst.Id, "bsuid:US.1"); err == nil && w != nil {
		t.Fatalf("a group message opened a 1:1 window: %+v", w)
	}
}

// ---- status ----------------------------------------------------------------

func TestReceiptCarriesBillingCallbackAndGroupData(t *testing.T) {
	svc, _, _, sink, _ := newWABAService(t, nil)
	receive(t, svc, "messages", `{`+meta+`,"statuses":[{"id":"wamid.s","status":"delivered","timestamp":"`+now()+`",
		"recipient_id":"GROUP-42","recipient_type":"group","recipient_participant_id":"5511888888888",
		"biz_opaque_callback_data":"order-9","pricing":{"billable":true,"pricing_model":"PMP","type":"regular","category":"group_utility"}}]}`)
	r := byName(sink.snapshot(), "Receipt")
	if dig(r, "data", "pricing", "pricing_model") != "PMP" || dig(r, "data", "bizOpaqueCallbackData") != "order-9" {
		t.Fatalf("billing = %v", r["data"])
	}
	if dig(r, "data", "Chat") != "GROUP-42" || dig(r, "data", "groupId") != "GROUP-42" || dig(r, "data", "participant") != "5511888888888" {
		t.Fatalf("group = %v", r["data"])
	}
	if dig(r, "data", "cloudStatus", "recipient_type") != "group" {
		t.Fatal("raw status missing")
	}
}

// ---- coexistence -----------------------------------------------------------

func TestBusinessAppEchoBecomesASentMessage(t *testing.T) {
	svc, inst, messages, sink, _ := newWABAService(t, nil)
	receive(t, svc, "smb_message_echoes", `{`+meta+`,"message_echoes":[
		{"from":"15550001111","to":"5511888888888","id":"wamid.e1","timestamp":"`+now()+`","type":"text","text":{"body":"sent from the phone"}}]}`)

	row, err := messages.GetMessageByIDForInstance(inst.Id, "wamid.e1")
	if err != nil || !row.IsFromMe || row.TextContent != "sent from the phone" || row.ChatJid != "5511888888888@s.whatsapp.net" {
		t.Fatalf("stored = %+v, %v", row, err)
	}
	sent := byName(sink.snapshot(), "SendMessage")
	if sent == nil || dig(sent, "data", "fromBusinessApp") != true || dig(sent, "data", "Info", "IsFromMe") != true {
		t.Fatalf("SendMessage = %v", sent)
	}
	// Still recorded as an account event, as before.
	if events, _ := svc.repo.ListAccountEvents(inst.Id, "smb_message_echoes", 10, 0); len(events) != 1 {
		t.Fatalf("account events = %d", len(events))
	}

	// A revoke from the app tombstones the original.
	receive(t, svc, "smb_message_echoes", `{`+meta+`,"message_echoes":[
		{"from":"15550001111","to":"5511888888888","id":"wamid.e2","timestamp":"`+now()+`","type":"revoke","revoke":{"original_message_id":"wamid.e1"}}]}`)
	revoke, err := messages.GetMessageByIDForInstance(inst.Id, "wamid.e2")
	if err != nil || revoke.MessageType != "delete" || revoke.QuotedMessageID != "wamid.e1" {
		t.Fatalf("revoke row = %+v, %v", revoke, err)
	}
	if original, _ := messages.GetMessageByIDForInstance(inst.Id, "wamid.e1"); original.MessageType != "deleted" {
		t.Fatalf("the original was not tombstoned: %+v", original)
	}
}

func TestHistorySyncStoresBothSidesAndReportsProgress(t *testing.T) {
	svc, inst, messages, sink, _ := newWABAService(t, nil)
	receive(t, svc, "history", `{`+meta+`,"history":[{"metadata":{"phase":1,"chunk_order":2,"progress":55},
		"threads":[{"id":"5511888888888","messages":[
			{"from":"5511888888888","id":"wamid.h1","timestamp":"1767000000","type":"text","text":{"body":"old question"},"history_context":{"status":"READ"}},
			{"from":"15550001111","to":"5511888888888","id":"wamid.h2","timestamp":"1767000060","type":"text","text":{"body":"old answer"},"history_context":{"status":"DELIVERED"}}]}]}]}`)

	in, err := messages.GetMessageByIDForInstance(inst.Id, "wamid.h1")
	if err != nil || in.IsFromMe || in.TextContent != "old question" {
		t.Fatalf("inbound history = %+v, %v", in, err)
	}
	out, err := messages.GetMessageByIDForInstance(inst.Id, "wamid.h2")
	if err != nil || !out.IsFromMe || out.Status != "Delivered" {
		t.Fatalf("outbound history = %+v, %v", out, err)
	}
	h := byName(sink.snapshot(), "HistorySync")
	if dig(h, "data", "progress") != float64(55) || dig(h, "data", "messages") != float64(2) {
		t.Fatalf("HistorySync = %v", h)
	}
}

func TestHistorySharingTurnedOffIsReported(t *testing.T) {
	svc, _, _, sink, _ := newWABAService(t, nil)
	receive(t, svc, "history", `{`+meta+`,"history":[{"errors":[{"code":2593109,"title":"History sync is turned off by the business from the WhatsApp Business App"}]}]}`)
	if dig(byName(sink.snapshot(), "HistorySync"), "data", "historySharingDisabled") != true {
		t.Fatal("history sharing off was not reported")
	}
}

func TestAppContactSyncEmitsContacts(t *testing.T) {
	svc, inst, _, sink, _ := newWABAService(t, nil)
	receive(t, svc, "smb_app_state_sync", `{`+meta+`,"state_sync":[
		{"type":"contact","contact":{"full_name":"Bia Souza","first_name":"Bia","phone_number":"5511777777777"},"action":"add","metadata":{"timestamp":"1767000000"}}]}`)
	c := byName(sink.snapshot(), "Contact")
	if dig(c, "data", "fullName") != "Bia Souza" || dig(c, "data", "jid") != "5511777777777@s.whatsapp.net" {
		t.Fatalf("Contact = %v", c)
	}
	if got, err := svc.repo.FindContactByWAID(inst.Id, "5511777777777"); err != nil || got == nil {
		t.Fatalf("contact not registered: %v", err)
	}
}

func TestRequestCoexistenceSync(t *testing.T) {
	graph := &fakeGraph{answers: map[string]string{"POST /smb_app_data": `{"messaging_product":"whatsapp","request_id":"req-1"}`}}
	svc, inst, _, _, _ := newWABAService(t, graph)
	out, err := svc.RequestCoexistenceSync(context.Background(), inst, nil)
	if err != nil || len(out) != 2 || out[0].RequestID != "req-1" {
		t.Fatalf("out = %+v, %v", out, err)
	}
	calls := graph.find(http.MethodPost, "/phone-1/smb_app_data")
	if len(calls) != 2 || bodyOf(t, calls[0])["sync_type"] != "smb_app_state_sync" || bodyOf(t, calls[1])["sync_type"] != "history" {
		t.Fatalf("calls = %+v", calls)
	}
	if _, err := svc.RequestCoexistenceSync(context.Background(), inst, []string{"nope"}); err == nil {
		t.Fatal("an unknown sync type was accepted")
	}
}

func TestEmbeddedSignupCoexistenceOption(t *testing.T) {
	svc, inst, _, _, cfg := newWABAService(t, nil)
	cfg.CloudAPIEmbeddedConfigID, cfg.CloudAPIEmbeddedRedirectURI = "cfg-1", "https://wamux.example/cb"
	cfg.CloudAPIGraphVersion = "v28.0"
	plain, err := svc.StartEmbeddedSignup(inst)
	if err != nil || strings.Contains(plain.URL, "extras") || !strings.Contains(plain.URL, "/v28.0/dialog/oauth") {
		t.Fatalf("plain = %v, %v", plain, err)
	}
	coex, err := svc.StartEmbeddedSignupWith(inst, EmbeddedOptions{Coexistence: true})
	if err != nil || !strings.Contains(coex.URL, "whatsapp_business_app_onboarding") {
		t.Fatalf("coexistence = %v, %v", coex, err)
	}
}

// ---- block list and profile ----------------------------------------------

func TestBlockUsersByPhoneAndBSUID(t *testing.T) {
	graph := &fakeGraph{answers: map[string]string{
		"POST /block_users": `{"messaging_product":"whatsapp","block_users":{"added_users":[{"input":"+5511888888888","wa_id":"5511888888888"},{"input":"US.9","user_id":"US.9"}]}}`,
	}}
	svc, inst, _, _, _ := newWABAService(t, graph)
	res, err := svc.BlockUsers(context.Background(), inst, []string{"5511888888888@s.whatsapp.net", "US.9"})
	if err != nil || len(res.Done) != 2 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	sent := bodyOf(t, graph.find(http.MethodPost, "/phone-1/block_users")[0])["block_users"].([]any)
	if sent[0].(map[string]any)["user"] != "+5511888888888" || sent[1].(map[string]any)["user_id"] != "US.9" {
		t.Fatalf("entries = %v", sent)
	}
}

func TestListBlockedUsersFollowsCursors(t *testing.T) {
	graph := &fakeGraph{answer: func(r *http.Request) (string, bool) {
		if !strings.HasSuffix(r.URL.Path, "/block_users") {
			return "", false
		}
		if r.URL.Query().Get("after") == "c1" {
			return `{"data":[{"user_id":"US.2"}],"paging":{"cursors":{"after":"c2"}}}`, true
		}
		return `{"data":[{"wa_id":"5511888888888"}],"paging":{"cursors":{"after":"c1"},"next":"https://next"}}`, true
	}}
	svc, inst, _, _, _ := newWABAService(t, graph)
	users, err := svc.ListBlockedUsers(context.Background(), inst)
	if err != nil || len(users) != 2 || users[0].WAID != "5511888888888" || users[1].UserID != "US.2" {
		t.Fatalf("users = %+v, %v", users, err)
	}
	if calls := graph.find(http.MethodGet, "/phone-1/block_users"); len(calls) != 2 {
		t.Fatalf("pages fetched = %d, want 2", len(calls))
	}
}

func TestBusinessProfileUpdateAndPicture(t *testing.T) {
	graph := &fakeGraph{answers: map[string]string{
		"POST /whatsapp_business_profile": `{"success":true}`,
		"GET /whatsapp_business_profile":  `{"data":[{"about":"Open 9-5","websites":["https://x.example"],"profile_picture_url":"https://pps/1"}]}`,
		"POST /app-1/uploads":             `{"id":"upload:SESSION"}`,
		"POST /upload:SESSION":            `{"h":"HANDLE"}`,
	}}
	svc, inst, _, _, _ := newWABAService(t, graph)

	about := "We answer in minutes"
	if err := svc.UpdateBusinessProfile(context.Background(), inst, BusinessProfile{About: &about}); err != nil {
		t.Fatal(err)
	}
	if b := bodyOf(t, graph.find(http.MethodPost, "/whatsapp_business_profile")[0]); b["about"] != about || b["messaging_product"] != "whatsapp" {
		t.Fatalf("update body = %v", b)
	}
	long := strings.Repeat("x", 140)
	if err := svc.UpdateBusinessProfile(context.Background(), inst, BusinessProfile{About: &long}); err == nil {
		t.Fatal("an about over 139 characters was accepted")
	}
	got, err := svc.GetBusinessProfile(context.Background(), inst)
	if err != nil || *got.About != "Open 9-5" || got.ProfilePictureURL != "https://pps/1" {
		t.Fatalf("profile = %+v, %v", got, err)
	}

	png := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	if err := svc.SetBusinessProfilePicture(context.Background(), inst, png); err != nil {
		t.Fatal(err)
	}
	upload := graph.find(http.MethodPost, "/upload:SESSION")[0]
	if upload.Header.Get("Authorization") != "OAuth token-1" || upload.Header.Get("file_offset") != "0" || string(upload.Body) != string(png) {
		t.Fatalf("upload = %+v", upload.Header)
	}
	posts := graph.find(http.MethodPost, "/whatsapp_business_profile")
	if bodyOf(t, posts[len(posts)-1])["profile_picture_handle"] != "HANDLE" {
		t.Fatal("the handle was not set on the profile")
	}
	if err := svc.SetBusinessProfilePicture(context.Background(), inst, []byte("GIF89a....")); err == nil {
		t.Fatal("a GIF was accepted")
	}
}

// ---- new message types -----------------------------------------------------

const sendOK = `{"messaging_product":"whatsapp","contacts":[{"input":"5511888888888","wa_id":"5511888888888"}],"messages":[{"id":"wamid.out"}]}`

func TestCarouselPayloadAndRules(t *testing.T) {
	graph := &fakeGraph{answers: map[string]string{"POST /messages": sendOK}}
	svc, inst, _, _, _ := newWABAService(t, graph)
	card := func(img string) channel.CarouselCard {
		return channel.CarouselCard{ImageURL: img, Body: "card", QuickReplies: []channel.InteractiveButton{{ID: "a", Text: "Buy"}}}
	}
	msg := channel.CarouselMessage{To: "5511888888888", Body: "Pick one", Cards: []channel.CarouselCard{card("https://i/1"), card("https://i/2")}}
	if _, err := svc.SendCarousel(context.Background(), inst, msg); err != nil {
		t.Fatal(err)
	}
	in := bodyOf(t, graph.find(http.MethodPost, "/phone-1/messages")[0])["interactive"].(map[string]any)
	cards := dig(in, "action", "cards").([]any)
	if in["type"] != "carousel" || len(cards) != 2 || dig(cards[1], "card_index") != float64(1) ||
		dig(cards[0], "header", "image", "link") != "https://i/1" {
		t.Fatalf("interactive = %v", in)
	}

	bad := []channel.CarouselMessage{
		{To: "1", Body: "x", Cards: []channel.CarouselCard{card("https://i/1")}},           // one card
		{To: "1", Cards: []channel.CarouselCard{card("https://i/1"), card("https://i/2")}}, // no body
		{To: "1", Body: "x", Cards: []channel.CarouselCard{card("https://i/1"), card("")}}, // no media
		{To: "1", Body: "x", Cards: []channel.CarouselCard{card("https://i/1"), {ImageURL: "https://i/2", // different buttons
			URLButton: &channel.InteractiveButton{Text: "Go", URL: "https://x"}}}},
	}
	for i, m := range bad {
		var apiErr *APIError
		if _, err := svc.SendCarousel(context.Background(), inst, m); !errors.As(err, &apiErr) || apiErr.Code != "invalid_request" {
			t.Errorf("bad carousel %d: %v", i, err)
		}
	}
}

func TestLocationRequestCallButtonAndAddress(t *testing.T) {
	graph := &fakeGraph{answers: map[string]string{"POST /messages": sendOK}}
	svc, inst, _, _, _ := newWABAService(t, graph)
	ctx := context.Background()

	if _, err := svc.SendLocationRequest(ctx, inst, channel.LocationRequestMessage{To: "5511888888888", Body: "Where?"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendCallButton(ctx, inst, channel.CallButtonMessage{To: "5511888888888", Body: "Call us", DisplayText: "Call", TTLMinutes: 60, Payload: "p1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendAddress(ctx, inst, channel.AddressMessage{To: "919999999999", Body: "Address?", Values: map[string]any{"city": "Pune"}}); err != nil {
		t.Fatal(err)
	}
	sent := graph.find(http.MethodPost, "/phone-1/messages")
	loc := bodyOf(t, sent[0])["interactive"]
	call := bodyOf(t, sent[1])["interactive"]
	addr := bodyOf(t, sent[2])["interactive"]
	if dig(loc, "type") != "location_request_message" || dig(loc, "action", "name") != "send_location" {
		t.Fatalf("location request = %v", loc)
	}
	if dig(call, "type") != "voice_call" || dig(call, "action", "parameters", "ttl_minutes") != float64(60) || dig(call, "action", "parameters", "payload") != "p1" {
		t.Fatalf("call button = %v", call)
	}
	if dig(addr, "action", "parameters", "country") != "IN" || dig(addr, "action", "parameters", "values", "city") != "Pune" {
		t.Fatalf("address = %v", addr)
	}

	if _, err := svc.SendAddress(ctx, inst, channel.AddressMessage{To: "1", Body: "x", Country: "BR"}); err == nil {
		t.Fatal("an address message outside India was accepted")
	}
	if _, err := svc.SendCallButton(ctx, inst, channel.CallButtonMessage{To: "1", Body: "x", TTLMinutes: 50000}); err == nil {
		t.Fatal("a ttl over 43200 minutes was accepted")
	}
}

func TestAddressReplyIsParsed(t *testing.T) {
	svc, _, _, sink, _ := newWABAService(t, nil)
	receive(t, svc, "messages", `{`+meta+`,"contacts":[{"profile":{"name":"Ravi"},"wa_id":"919999999999"}],
		"messages":[{"from":"919999999999","id":"wamid.a","timestamp":"`+now()+`","type":"interactive",
		"interactive":{"type":"nfm_reply","nfm_reply":{"name":"address_message","body":"Pune","response_json":"{\"values\":{\"city\":\"Pune\"}}"}}}]}`)
	msg := byName(sink.snapshot(), "Message")
	if dig(msg, "data", "nfmReply", "response", "values", "city") != "Pune" || dig(msg, "data", "messageType") != "nfm_reply" {
		t.Fatalf("nfm reply = %v", dig(msg, "data", "nfmReply"))
	}
}

// ---- marketing messages ----------------------------------------------------

func TestMarketingTemplateGoesToMarketingMessagesAPI(t *testing.T) {
	graph := &fakeGraph{answers: map[string]string{
		"POST /marketing_messages": sendOK, "POST /messages": sendOK,
		"GET /waba-1": `{"marketing_messages_onboarding_status":"ONBOARDED","id":"waba-1"}`,
	}}
	svc, inst, _, _, _ := newWABAService(t, graph)
	ctx := context.Background()
	tpl := channel.TemplateMessage{To: "5511888888888", Name: "promo", Language: "pt_BR"}

	if _, err := svc.SendTemplate(ctx, inst, tpl); err != nil {
		t.Fatal(err)
	}
	tpl.MarketingMessages, tpl.ProductPolicy = true, "strict"
	if _, err := svc.SendTemplate(ctx, inst, tpl); err != nil {
		t.Fatal(err)
	}
	if len(graph.find(http.MethodPost, "/phone-1/messages")) != 1 {
		t.Fatal("a plain template did not use /messages")
	}
	mm := graph.find(http.MethodPost, "/phone-1/marketing_messages")
	if len(mm) != 1 || bodyOf(t, mm[0])["product_policy"] != "STRICT" {
		t.Fatalf("marketing send = %+v", mm)
	}
	tpl.ProductPolicy = "sometimes"
	if _, err := svc.SendTemplate(ctx, inst, tpl); err == nil {
		t.Fatal("an unknown product policy was accepted")
	}
	status, err := svc.MarketingMessagesStatus(ctx, inst)
	if err != nil || status["status"] != "ONBOARDED" {
		t.Fatalf("status = %v, %v", status, err)
	}
}
