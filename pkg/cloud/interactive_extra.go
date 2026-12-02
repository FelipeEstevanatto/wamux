package cloud

// Interactive message types beyond buttons and lists: media carousel, location
// request, call button and address (India only).

import (
	"context"
	"net/http"
	"strings"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
)

func invalid(msg string) error {
	return &APIError{Status: http.StatusUnprocessableEntity, Code: "invalid_request", Message: msg}
}

// sendInteractiveObject sends one interactive object inside the 24-hour window.
func (s *Service) sendInteractiveObject(ctx context.Context, instance *instance_model.Instance, to, recipient, rType, replyTo, operationID, label string, interactive map[string]any) (channel.Result, error) {
	if err := validateRecipientType(rType); err != nil {
		return channel.Result{}, err
	}
	c, token, err := s.credentialsToken(instance.Id)
	if err != nil {
		return channel.Result{}, err
	}
	to, recipient, err = target(to, recipient)
	if err != nil {
		return channel.Result{}, err
	}
	if err := s.ensureWindow(instance, c, recipient, to, false); err != nil {
		return channel.Result{}, err
	}
	payload := map[string]any{
		"messaging_product": "whatsapp", "recipient_type": recipientType(rType),
		"type": "interactive", "interactive": interactive,
	}
	addTarget(payload, to, recipient)
	addReply(payload, replyTo)
	addOperation(payload, operationID)
	resp, err := s.sendPayload(ctx, token, c.PhoneNumberID, payload)
	if err != nil {
		return channel.Result{}, s.sendError(err)
	}
	return s.recordOutbound(instance, c, resp, to, recipient, "interactive", label, "", "", "", operationID)
}

// SendCarousel sends an interactive media carousel. Meta's rules: 2 to 10
// cards, a required body, an image or video on every card, and the same
// buttons on every card: one URL button, or quick replies.
func (s *Service) SendCarousel(ctx context.Context, instance *instance_model.Instance, msg channel.CarouselMessage) (result channel.Result, err error) {
	defer func() { s.observeSend("carousel", err) }()
	if strings.TrimSpace(msg.Body) == "" {
		return channel.Result{}, invalid("a Cloud carousel needs a body")
	}
	if len([]rune(msg.Body)) > 1024 {
		return channel.Result{}, invalid("the carousel body is limited to 1024 characters")
	}
	if len(msg.Cards) < 2 || len(msg.Cards) > 10 {
		return channel.Result{}, invalid("a Cloud carousel has 2 to 10 cards")
	}
	firstURL, firstReplies := msg.Cards[0].URLButton != nil, len(msg.Cards[0].QuickReplies)
	cards := make([]map[string]any, 0, len(msg.Cards))
	for i, card := range msg.Cards {
		var header map[string]any
		switch {
		case card.ImageURL != "":
			header = map[string]any{"type": "image", "image": map[string]any{"link": card.ImageURL}}
		case card.VideoURL != "":
			header = map[string]any{"type": "video", "video": map[string]any{"link": card.VideoURL}}
		default:
			return channel.Result{}, invalid("every carousel card needs an image or a video")
		}
		hasURL := card.URLButton != nil
		if hasURL == (len(card.QuickReplies) > 0) {
			return channel.Result{}, invalid("each carousel card needs one URL button or quick-reply buttons, not both")
		}
		if hasURL != firstURL || len(card.QuickReplies) != firstReplies {
			return channel.Result{}, invalid("every carousel card must have the same buttons")
		}
		out := map[string]any{"card_index": i, "type": "cta_url", "header": header}
		if card.Body != "" {
			if len([]rune(card.Body)) > 160 {
				return channel.Result{}, invalid("a carousel card body is limited to 160 characters")
			}
			out["body"] = map[string]any{"text": card.Body}
		}
		if hasURL {
			if card.URLButton.URL == "" || len([]rune(card.URLButton.Text)) > 20 {
				return channel.Result{}, invalid("a carousel URL button needs a URL and a label of at most 20 characters")
			}
			out["action"] = map[string]any{"name": "cta_url", "parameters": map[string]any{
				"display_text": card.URLButton.Text, "url": card.URLButton.URL,
			}}
		} else {
			buttons := make([]map[string]any, 0, len(card.QuickReplies))
			for _, b := range card.QuickReplies {
				if b.ID == "" || b.Text == "" || len([]rune(b.Text)) > 20 || len(b.ID) > 256 {
					return channel.Result{}, invalid("a carousel quick reply needs an id (at most 256) and a title (at most 20 characters)")
				}
				buttons = append(buttons, map[string]any{"type": "quick_reply", "quick_reply": map[string]any{"id": b.ID, "title": b.Text}})
			}
			out["action"] = map[string]any{"buttons": buttons}
		}
		cards = append(cards, out)
	}
	return s.sendInteractiveObject(ctx, instance, msg.To, msg.Recipient, msg.RecipientType, msg.ReplyTo, msg.OperationID, "carousel", map[string]any{
		"type": "carousel", "body": map[string]any{"text": msg.Body},
		"action": map[string]any{"cards": cards},
	})
}

// SendLocationRequest asks the recipient to share their location; the answer
// arrives as a location message.
func (s *Service) SendLocationRequest(ctx context.Context, instance *instance_model.Instance, msg channel.LocationRequestMessage) (result channel.Result, err error) {
	defer func() { s.observeSend("location_request", err) }()
	if strings.TrimSpace(msg.Body) == "" || len([]rune(msg.Body)) > 1024 {
		return channel.Result{}, invalid("a location request needs a body of at most 1024 characters")
	}
	return s.sendInteractiveObject(ctx, instance, msg.To, msg.Recipient, msg.RecipientType, msg.ReplyTo, msg.OperationID, "location_request", map[string]any{
		"type": "location_request_message", "body": map[string]any{"text": msg.Body},
		"action": map[string]any{"name": "send_location"},
	})
}

// SendCallButton sends a button that starts a WhatsApp call to the business.
// The payload comes back as cta_payload on the calls webhook.
func (s *Service) SendCallButton(ctx context.Context, instance *instance_model.Instance, msg channel.CallButtonMessage) (result channel.Result, err error) {
	defer func() { s.observeSend("call_button", err) }()
	if strings.TrimSpace(msg.Body) == "" {
		return channel.Result{}, invalid("a call button message needs a body")
	}
	params := map[string]any{}
	if msg.DisplayText != "" {
		if len([]rune(msg.DisplayText)) > 20 {
			return channel.Result{}, invalid("the call button label is limited to 20 characters")
		}
		params["display_text"] = msg.DisplayText
	}
	if msg.TTLMinutes != 0 {
		if msg.TTLMinutes < 1 || msg.TTLMinutes > 43200 {
			return channel.Result{}, invalid("ttlMinutes must be between 1 and 43200")
		}
		params["ttl_minutes"] = msg.TTLMinutes
	}
	if msg.Payload != "" {
		if len(msg.Payload) > 512 {
			return channel.Result{}, invalid("the call button payload is limited to 512 characters")
		}
		params["payload"] = msg.Payload
	}
	action := map[string]any{"name": "voice_call"}
	if len(params) > 0 {
		action["parameters"] = params
	}
	return s.sendInteractiveObject(ctx, instance, msg.To, msg.Recipient, msg.RecipientType, msg.ReplyTo, msg.OperationID, "call_button", map[string]any{
		"type": "voice_call", "body": map[string]any{"text": msg.Body}, "action": action,
	})
}

// SendAddress asks for a delivery address. Meta supports it only for Indian
// businesses messaging Indian customers; the answer arrives as an nfm_reply.
func (s *Service) SendAddress(ctx context.Context, instance *instance_model.Instance, msg channel.AddressMessage) (result channel.Result, err error) {
	defer func() { s.observeSend("address", err) }()
	if strings.TrimSpace(msg.Body) == "" {
		return channel.Result{}, invalid("an address message needs a body")
	}
	country := strings.ToUpper(strings.TrimSpace(msg.Country))
	if country == "" {
		country = "IN"
	}
	if country != "IN" {
		return channel.Result{}, invalid("Meta supports address messages only in India (country IN)")
	}
	params := map[string]any{"country": country}
	if len(msg.Values) > 0 {
		params["values"] = msg.Values
	}
	if len(msg.SavedAddresses) > 0 {
		params["saved_addresses"] = msg.SavedAddresses
	}
	if len(msg.ValidationErrors) > 0 {
		params["validation_errors"] = msg.ValidationErrors
	}
	return s.sendInteractiveObject(ctx, instance, msg.To, msg.Recipient, msg.RecipientType, msg.ReplyTo, msg.OperationID, "address", map[string]any{
		"type": "address_message", "body": map[string]any{"text": msg.Body},
		"action": map[string]any{"name": "address_message", "parameters": params},
	})
}
