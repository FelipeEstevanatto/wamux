// Package router sends the message actions a Cloud API instance supports
// (react, mark read) to the Cloud adapter and everything else to the whatsmeow
// implementation, like pkg/sendMessage/router does for sends.
package router

import (
	"context"
	"strings"
	"time"
	"unicode"

	"go.mau.fi/whatsmeow/types"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	cloud_service "github.com/felipeestevanatto/wamux/pkg/cloud"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	message_service "github.com/felipeestevanatto/wamux/pkg/message/service"
)

// cloudActions is the part of the Cloud service the router uses.
type cloudActions interface {
	SendReaction(ctx context.Context, instance *instance_model.Instance, msg channel.ReactionMessage) (channel.Result, error)
	MarkRead(ctx context.Context, instance *instance_model.Instance, messageID string, typing bool) error
}

// Router implements message_service.MessageService. Methods it does not
// override go to the embedded whatsmeow service.
type Router struct {
	message_service.MessageService
	cloud cloudActions
}

var _ message_service.MessageService = (*Router)(nil)

// New wraps service. cloud may be nil when the Cloud API is disabled.
func New(service message_service.MessageService, cloud *cloud_service.Service) *Router {
	r := &Router{MessageService: service}
	if cloud != nil {
		r.cloud = cloud
	}
	return r
}

func isCloud(inst *instance_model.Instance) bool {
	return inst != nil && channel.Normalize(inst.Integration) == channel.KindCloud
}

// React sends a reaction. On Cloud an empty emoji (or "remove", as on WhatsApp
// Web) removes it.
func (r *Router) React(data *message_service.ReactStruct, inst *instance_model.Instance) (*message_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.MessageService.React(data, inst)
	}
	if r.cloud == nil {
		return nil, &channel.NotImplementedError{Channel: channel.KindCloud, Op: "message/react"}
	}
	emoji := data.Reaction
	if emoji == "remove" {
		emoji = ""
	}
	to, recipient := cloudTarget(data.Number)
	res, err := r.cloud.SendReaction(context.Background(), inst, channel.ReactionMessage{
		To: to, Recipient: recipient, MessageID: data.Id, Emoji: emoji,
	})
	if err != nil {
		return nil, err
	}
	out := &message_service.MessageSendStruct{Info: types.MessageInfo{
		ID: types.MessageID(res.ID), Timestamp: res.Timestamp, Type: "reaction",
	}}
	if res.WAID != "" {
		out.Info.Chat = types.NewJID(res.WAID, types.DefaultUserServer)
	}
	return out, nil
}

// MarkRead marks each message as read. Cloud marks one message per call, and
// reading a message also reads the ones before it in the chat.
func (r *Router) MarkRead(data *message_service.MarkReadStruct, inst *instance_model.Instance) (string, error) {
	if !isCloud(inst) {
		return r.MessageService.MarkRead(data, inst)
	}
	if r.cloud == nil {
		return "", &channel.NotImplementedError{Channel: channel.KindCloud, Op: "message/markread"}
	}
	for _, id := range data.Id {
		if err := r.cloud.MarkRead(context.Background(), inst, id, false); err != nil {
			return "", err
		}
	}
	return time.Now().String(), nil
}

// cloudTarget splits the API's number field into a phone number or a BSUID
// (such as "US.13491208655302741918"), which contains letters.
func cloudTarget(number string) (to, recipient string) {
	number = strings.TrimSpace(number)
	if user, _, ok := strings.Cut(number, "@"); ok {
		number = user
	}
	if strings.IndexFunc(number, unicode.IsLetter) >= 0 {
		return "", number
	}
	return number, ""
}
