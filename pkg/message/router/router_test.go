package router

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	message_service "github.com/felipeestevanatto/wamux/pkg/message/service"
)

type fakeCloud struct {
	reactions []channel.ReactionMessage
	read      []string
	err       error
}

func (f *fakeCloud) SendReaction(_ context.Context, _ *instance_model.Instance, msg channel.ReactionMessage) (channel.Result, error) {
	f.reactions = append(f.reactions, msg)
	return channel.Result{ID: "wamid.r", WAID: "5511999999999", Timestamp: time.Unix(1, 0)}, f.err
}

func (f *fakeCloud) MarkRead(_ context.Context, _ *instance_model.Instance, id string, _ bool) error {
	f.read = append(f.read, id)
	return f.err
}

// fakeWeb is the whatsmeow service; it records what reached it.
type fakeWeb struct {
	message_service.MessageService
	reacted, marked bool
}

func (f *fakeWeb) React(*message_service.ReactStruct, *instance_model.Instance) (*message_service.MessageSendStruct, error) {
	f.reacted = true
	return &message_service.MessageSendStruct{}, nil
}

func (f *fakeWeb) MarkRead(*message_service.MarkReadStruct, *instance_model.Instance) (string, error) {
	f.marked = true
	return "ts", nil
}

var (
	cloudInst = &instance_model.Instance{Id: "c", Integration: string(channel.KindCloud)}
	webInst   = &instance_model.Instance{Id: "w", Integration: string(channel.KindWhatsAppWeb)}
)

func TestReactGoesToTheInstancesChannel(t *testing.T) {
	cloud, web := &fakeCloud{}, &fakeWeb{}
	r := &Router{MessageService: web, cloud: cloud}

	out, err := r.React(&message_service.ReactStruct{Number: "5511999999999@s.whatsapp.net", Id: "wamid.x", Reaction: "👍"}, cloudInst)
	if err != nil || web.reacted || len(cloud.reactions) != 1 {
		t.Fatalf("cloud react: err=%v web=%v cloud=%v", err, web.reacted, cloud.reactions)
	}
	got := cloud.reactions[0]
	if got.To != "5511999999999" || got.MessageID != "wamid.x" || got.Emoji != "👍" {
		t.Fatalf("reaction = %+v", got)
	}
	if out.Info.ID != "wamid.r" || out.Info.Chat.User != "5511999999999" {
		t.Fatalf("result = %+v", out.Info)
	}

	if _, err := r.React(&message_service.ReactStruct{Number: "5511", Id: "x", Reaction: "👍"}, webInst); err != nil || !web.reacted {
		t.Fatalf("web react did not reach whatsmeow: %v", err)
	}
}

func TestCloudReactionRemovalAndBSUID(t *testing.T) {
	cloud := &fakeCloud{}
	r := &Router{MessageService: &fakeWeb{}, cloud: cloud}
	if _, err := r.React(&message_service.ReactStruct{Number: "US.13491208655302741918", Id: "wamid.x", Reaction: "remove"}, cloudInst); err != nil {
		t.Fatal(err)
	}
	got := cloud.reactions[0]
	if got.Emoji != "" || got.Recipient != "US.13491208655302741918" || got.To != "" {
		t.Fatalf("reaction = %+v", got)
	}
}

func TestMarkReadGoesToTheInstancesChannel(t *testing.T) {
	cloud, web := &fakeCloud{}, &fakeWeb{}
	r := &Router{MessageService: web, cloud: cloud}
	if _, err := r.MarkRead(&message_service.MarkReadStruct{Number: "5511", Id: []string{"a", "b"}}, cloudInst); err != nil {
		t.Fatal(err)
	}
	if web.marked || len(cloud.read) != 2 {
		t.Fatalf("web=%v cloud=%v", web.marked, cloud.read)
	}
	if _, err := r.MarkRead(&message_service.MarkReadStruct{Number: "5511", Id: []string{"a"}}, webInst); err != nil || !web.marked {
		t.Fatalf("web mark read did not reach whatsmeow: %v", err)
	}
}

func TestCloudErrorsAndMissingAdapter(t *testing.T) {
	boom := errors.New("graph down")
	r := &Router{MessageService: &fakeWeb{}, cloud: &fakeCloud{err: boom}}
	if _, err := r.React(&message_service.ReactStruct{Number: "1", Id: "x", Reaction: "👍"}, cloudInst); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	none := New(&fakeWeb{}, nil)
	if _, err := none.MarkRead(&message_service.MarkReadStruct{Id: []string{"a"}}, cloudInst); !errors.Is(err, channel.ErrNotImplemented) {
		t.Fatalf("err = %v", err)
	}
}
