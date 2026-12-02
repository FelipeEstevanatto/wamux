package cloud

// Coexistence: a number used by both the WhatsApp Business app and the Cloud
// API. Meta mirrors the app's side over three webhook fields:
//
//   - smb_message_echoes: each message the business sends from the app
//   - history: the app's chat history, in chunks, once a sync is requested
//   - smb_app_state_sync: the app's contacts, then each later add or remove
//
// They used to be stored only as raw account events, so a conversation held
// half in the app looked one-sided in history, the manager and webhooks. Here
// they become history rows and the same events the rest of WaMux emits
// (SendMessage, HistorySync, Contact). The account event is still recorded by
// processAccountChange first.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	cloud_model "github.com/felipeestevanatto/wamux/pkg/cloud/model"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	message_model "github.com/felipeestevanatto/wamux/pkg/message/model"
)

// historySyncDisabled is the history error Meta sends when the business turned
// history sharing off in the app.
const historySyncDisabled = 2593109

func (s *Service) processCoexistence(change webhookChange) error {
	var meta struct {
		Metadata webhookMetadata `json:"metadata"`
	}
	if err := json.Unmarshal(change.Value, &meta); err != nil || meta.Metadata.PhoneNumberID == "" {
		return nil // already stored as an account event; nothing to attribute it to
	}
	creds, err := s.repo.GetCredentialsByPhone(meta.Metadata.PhoneNumberID)
	if err != nil {
		return fmt.Errorf("%w: unknown phone number id", errSkipChange)
	}
	inst, err := s.instanceFor(creds.InstanceID)
	if err != nil {
		return fmt.Errorf("%w: instance not found", errSkipChange)
	}
	switch change.Field {
	case "smb_message_echoes":
		var v MessageEchoValue
		if err := json.Unmarshal(change.Value, &v); err != nil {
			return fmt.Errorf("%w: %v", errSkipChange, err)
		}
		for _, raw := range v.MessageEchoes {
			if err := s.processEcho(inst, v, raw); err != nil {
				return err
			}
		}
	case "history":
		var v HistoryValue
		if err := json.Unmarshal(change.Value, &v); err != nil {
			return fmt.Errorf("%w: %v", errSkipChange, err)
		}
		for _, chunk := range v.History {
			s.processHistoryChunk(inst, v.Metadata, chunk)
		}
	case "smb_app_state_sync":
		var v SmbAppStateSyncValue
		if err := json.Unmarshal(change.Value, &v); err != nil {
			return fmt.Errorf("%w: %v", errSkipChange, err)
		}
		s.processStateSync(inst, v)
	}
	s.markWebhook(inst.Id)
	return nil
}

// echoTarget is the part of an echo that inboundMessage does not model: who the
// business wrote to, and what an edit or revoke points at.
type echoTarget struct {
	To             string `json:"to"`
	ToUserID       string `json:"to_user_id"`
	ToParentUserID string `json:"to_parent_user_id"`
	Revoke         *struct {
		OriginalMessageID string `json:"original_message_id"`
	} `json:"revoke"`
	Edit *struct {
		OriginalMessageID string          `json:"original_message_id"`
		Message           json.RawMessage `json:"message"`
	} `json:"edit"`
}

func (s *Service) processEcho(inst *instance_model.Instance, value MessageEchoValue, raw json.RawMessage) error {
	var msg inboundMessage
	var target echoTarget
	if json.Unmarshal(raw, &msg) != nil || json.Unmarshal(raw, &target) != nil || msg.ID == "" {
		return nil
	}
	key := eventKey(inst.Id, "echo", msg.ID, "")
	claimed, err := s.repo.ClaimWebhookEvent(&cloud_model.WebhookEvent{EventKey: key, InstanceID: inst.Id, EventType: "echo"})
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	contact := webhookContact{WAID: target.To, UserID: target.ToUserID, ParentUserID: target.ToParentUserID}
	for _, c := range value.Contacts {
		if (target.ToUserID != "" && c.UserID == target.ToUserID) || (target.To != "" && c.WAID == target.To) {
			contact = c
			break
		}
	}
	contactID, err := s.resolveContact(inst.Id, contact, target.To, target.ToUserID)
	if err != nil {
		_ = s.repo.ReleaseWebhookEvent(key, "contact resolution failed")
		return err
	}
	chatJID := phoneJID(target.To)
	if chatJID == "" {
		chatJID = contactID
	}

	ts := parseCloudTimestamp(msg.Timestamp)
	messageType, text, media := inboundContent(msg)
	original := ""
	switch {
	case target.Edit != nil:
		messageType, original = "edit", target.Edit.OriginalMessageID
		var edited inboundMessage
		if json.Unmarshal(target.Edit.Message, &edited) == nil {
			_, text, _ = inboundContent(edited)
		}
	case target.Revoke != nil:
		// "delete" with the target in QuotedMessageID is how history records a
		// revoke, so the manager hides the original the same way.
		messageType, original, text = "delete", target.Revoke.OriginalMessageID, ""
	}

	row := message_model.Message{
		MessageID: msg.ID, InstanceId: inst.Id,
		Timestamp: ts.Format("2006-01-02 15:04:05"), Status: "Sent",
		Source: sourceFor(target.To, contactID), ChatJid: chatJID, SenderJid: chatJID,
		MessageType: messageType, TextContent: text, QuotedMessageID: original,
		IsFromMe: true, Channel: "cloud", ContactID: contactID,
	}
	if media != nil {
		row.MediaMimetype, row.FileName, row.FileSize = media.MimeType, media.Filename, media.FileSize
	}
	if s.messages != nil {
		if err := s.messages.InsertMessage(row); err != nil {
			_ = s.repo.ReleaseWebhookEvent(key, "persist failed")
			return err
		}
		if target.Revoke != nil && original != "" {
			tomb := row
			tomb.MessageID, tomb.TextContent, tomb.QuotedMessageID = original, "", ""
			_, _ = s.messages.MarkMessageDeleted(tomb, []string{chatJID}, true)
		}
	}
	if media != nil && media.ID != "" {
		_ = s.repo.CreateMediaJob(&cloud_model.MediaJob{
			InstanceID: inst.Id, MessageID: msg.ID, MediaID: media.ID,
			MimeType: media.MimeType, Filename: safeMediaFilename(media.Filename, msg.ID),
			DeclaredSize: media.FileSize, Status: "pending", NextAttemptAt: time.Now(),
		})
	}

	if s.events != nil {
		data := map[string]any{
			"Info": map[string]any{
				"ID": msg.ID, "Chat": chatJID, "Sender": chatJID, "IsFromMe": true,
				"IsGroup": false, "Timestamp": ts.UTC().Format(time.RFC3339),
			},
			"channel": "cloud", "contactId": contactID, "bsuid": target.ToUserID, "waId": target.To,
			"messageType": messageType, "text": text,
			// Sent from the WhatsApp Business app, not through WaMux.
			"fromBusinessApp": true,
			"cloudMessage":    raw,
		}
		if original != "" {
			data["originalMessageId"] = original
		}
		s.emit(inst, "sendmessage", map[string]any{
			"event": "SendMessage", "instanceId": inst.Id, "instanceName": inst.Name,
			"channel": "cloud", "data": data,
		})
	}
	_ = s.repo.MarkWebhookProcessed(key)
	return nil
}

// historyMessage is the part of a history message inboundMessage lacks.
type historyMessage struct {
	To             string `json:"to"`
	HistoryContext struct {
		Status string `json:"status"`
	} `json:"history_context"`
}

func (s *Service) processHistoryChunk(inst *instance_model.Instance, meta webhookMetadata, chunk historyChunk) {
	business := digits(meta.DisplayPhoneNumber)
	rows := make([]message_model.Message, 0)
	for _, thread := range chunk.Threads {
		threadContact := webhookContact{}
		if d := digits(thread.ID); d != "" && d == strings.TrimPrefix(thread.ID, "+") {
			threadContact.WAID = d
		} else {
			threadContact.UserID = thread.ID
		}
		contactID, err := s.resolveContact(inst.Id, threadContact, threadContact.WAID, threadContact.UserID)
		if err != nil {
			continue
		}
		chatJID := phoneJID(threadContact.WAID)
		if chatJID == "" {
			chatJID = contactID
		}
		for _, raw := range thread.Messages {
			var msg inboundMessage
			var extra historyMessage
			if json.Unmarshal(raw, &msg) != nil || json.Unmarshal(raw, &extra) != nil || msg.ID == "" {
				continue
			}
			fromMe := business != "" && digits(msg.From) == business
			messageType, text, media := inboundContent(msg)
			row := message_model.Message{
				MessageID: msg.ID, InstanceId: inst.Id,
				Timestamp: parseCloudTimestamp(msg.Timestamp).Format("2006-01-02 15:04:05"),
				Status:    historyStatus(extra.HistoryContext.Status, fromMe),
				Source:    sourceFor(threadContact.WAID, contactID), ChatJid: chatJID, SenderJid: chatJID,
				MessageType: messageType, TextContent: text, IsFromMe: fromMe,
				Channel: "cloud", ContactID: contactID,
			}
			if media != nil {
				row.MediaMimetype, row.FileName, row.FileSize = media.MimeType, media.Filename, media.FileSize
			}
			rows = append(rows, row)
		}
	}

	stored := 0
	if len(rows) > 0 && s.messages != nil {
		if report, err := s.messages.InsertHistoryMessages(rows); err == nil {
			stored = report.Inserted
		} else if s.logger != nil {
			s.logger.GetLogger(inst.Id).LogWarn("[%s] failed to store a Cloud history chunk: %v", inst.Id, err)
		}
	}

	data := map[string]any{
		"channel": "cloud", "phase": chunk.Metadata.Phase, "chunkOrder": chunk.Metadata.ChunkOrder,
		"progress": chunk.Metadata.Progress, "threads": len(chunk.Threads),
		"messages": len(rows), "stored": stored,
	}
	if len(chunk.Errors) > 0 {
		data["errors"] = chunk.Errors
		for _, e := range chunk.Errors {
			if e.Code == historySyncDisabled {
				data["historySharingDisabled"] = true
			}
		}
	}
	if s.events != nil {
		s.emit(inst, "historysync", map[string]any{
			"event": "HistorySync", "instanceId": inst.Id, "instanceName": inst.Name,
			"channel": "cloud", "data": data,
		})
	}
}

// historyStatus maps history_context.status (DELIVERED, READ, PLAYED, ERROR,
// PENDING...) to the status names history rows use.
func historyStatus(status string, fromMe bool) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "DELIVERED":
		return "Delivered"
	case "READ":
		return "Read"
	case "PLAYED":
		return "Played"
	case "ERROR", "FAILED":
		return "Failed"
	case "PENDING", "SENT":
		return "Sent"
	}
	if fromMe {
		return "Sent"
	}
	return "Received"
}

func (s *Service) processStateSync(inst *instance_model.Instance, v SmbAppStateSyncValue) {
	for _, item := range v.StateSync {
		if item.Type != "" && item.Type != "contact" {
			continue
		}
		c := item.Contact
		phone := digits(c.PhoneNumber)
		contactID := ""
		if !strings.EqualFold(item.Action, "remove") {
			wc := webhookContact{WAID: phone, UserID: c.UserID, ParentUserID: c.ParentUserID}
			wc.Profile.Name, wc.Profile.Username = c.FullName, c.Username
			contactID, _ = s.resolveContact(inst.Id, wc, phone, c.UserID)
		}
		if s.events == nil {
			continue
		}
		s.emit(inst, "contact", map[string]any{
			"event": "Contact", "instanceId": inst.Id, "instanceName": inst.Name, "channel": "cloud",
			"data": map[string]any{
				"action": item.Action, "fullName": c.FullName, "firstName": c.FirstName,
				"phone": phone, "jid": phoneJID(phone), "bsuid": c.UserID,
				"parentBsuid": c.ParentUserID, "username": c.Username, "contactId": contactID,
				"timestamp": item.Metadata.Timestamp, "fromBusinessApp": true,
			},
		})
	}
}

// CoexistenceSyncRequest is one accepted sync request. Meta answers right away;
// the data arrives later on the history and smb_app_state_sync webhooks.
type CoexistenceSyncRequest struct {
	Type      string `json:"type"`
	RequestID string `json:"requestId"`
}

var coexistenceSyncTypes = map[string]string{
	"contacts": "smb_app_state_sync",
	"history":  "history",
}

// RequestCoexistenceSync asks Meta to send the WhatsApp Business app's contacts
// and/or chat history. Meta allows each sync once per onboarding, within 24
// hours of it; after that the business has to onboard again.
func (s *Service) RequestCoexistenceSync(ctx context.Context, inst *instance_model.Instance, types []string) ([]CoexistenceSyncRequest, error) {
	if len(types) == 0 {
		types = []string{"contacts", "history"}
	}
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return nil, err
	}
	out := make([]CoexistenceSyncRequest, 0, len(types))
	for _, t := range types {
		syncType, ok := coexistenceSyncTypes[strings.ToLower(strings.TrimSpace(t))]
		if !ok {
			return out, &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "sync type must be contacts or history"}
		}
		raw, err := s.client.Request(ctx, token, http.MethodPost, c.PhoneNumberID+"/smb_app_data", map[string]any{
			"messaging_product": "whatsapp", "sync_type": syncType,
		})
		if err != nil {
			return out, MapGraphError(err)
		}
		var resp struct {
			RequestID string `json:"request_id"`
		}
		_ = json.Unmarshal(raw, &resp)
		out = append(out, CoexistenceSyncRequest{Type: strings.ToLower(t), RequestID: resp.RequestID})
		payload, _ := json.Marshal(map[string]any{"sync_type": syncType, "request_id": resp.RequestID})
		_ = s.repo.AddAccountEvent(&cloud_model.AccountEvent{
			InstanceID: inst.Id, Field: "coexistence_sync_request", EventType: "coexistence_sync_request",
			Payload: string(payload),
		})
	}
	return out, nil
}
