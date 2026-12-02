package cloud

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	cloud_model "github.com/felipeestevanatto/wamux/pkg/cloud/model"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
)

func (s *Service) publishMessage(inst *instance_model.Instance, value messageValue, msg inboundMessage, contactID string, contact webhookContact, ts time.Time, messageType, text string, media *mediaObject) {
	if s.events == nil || inst == nil {
		return
	}
	senderJID := phoneJID(msg.From)
	if senderJID == "" {
		senderJID = contactID
	}
	chatJID := senderJID
	if msg.GroupID != "" {
		chatJID = msg.GroupID
	}
	body := map[string]any{"conversation": text}
	if media != nil {
		body = map[string]any{
			messageType + "Message": map[string]any{
				"mimetype": media.MimeType, "caption": media.Caption,
				"fileName": media.Filename, "fileLength": media.FileSize,
				"mediaStatus": "pending",
			},
		}
	}
	if loc := msg.Location; loc != nil {
		body["locationMessage"] = map[string]any{
			"degreesLatitude": loc.Latitude, "degreesLongitude": loc.Longitude,
			"name": loc.Name, "address": loc.Address,
		}
	}
	key := map[string]any{"remoteJid": chatJID, "fromMe": false, "id": msg.ID}
	if msg.GroupID != "" {
		key["participant"] = senderJID
	}
	data := map[string]any{
		"key":      key,
		"pushName": contact.Profile.Name, "message": body, "messageType": messageType,
		"messageTimestamp": ts.Unix(), "source": sourceFor(msg.From, contactID),
		"contactId": contactID, "bsuid": msg.FromUserID,
		"parentBsuid": firstNonEmpty(contact.ParentUserID, msg.FromParentUserID),
		"username":    contact.Profile.Username, "waId": msg.From,

		// The same keys a whatsmeow Message event has, so one parser can read
		// both channels: data.Info.Chat/ID/PushName and data.Message.
		"Info": map[string]any{
			"Chat": chatJID, "Sender": senderJID, "ID": msg.ID, "IsFromMe": false,
			"IsGroup": msg.GroupID != "", "PushName": contact.Profile.Name,
			"Timestamp": ts.UTC().Format(time.RFC3339), "Type": whatsmeowInfoType(media),
		},
		"Message": body,
	}
	if msg.GroupID != "" {
		data["groupId"] = msg.GroupID
	}
	if r := nfmReply(msg); r != nil {
		data["nfmReply"] = r
	}
	if ctx := msg.Context; ctx != nil && ctx.ID != "" {
		data["quoted"] = map[string]any{"stanzaID": ctx.ID, "participant": phoneJID(ctx.From)}
		data["isQuoted"] = true
	}
	if ctx := msg.Context; ctx != nil && ctx.Forwarded {
		data["isForwarded"] = true
	}
	reply := buttonReply(msg)
	if reply != nil {
		data["reply"] = reply
	}
	if len(msg.raw) > 0 {
		data["cloudMessage"] = msg.raw
	}
	s.emit(inst, "message", map[string]any{
		"event": "Message", "instanceId": inst.Id, "instanceName": inst.Name, "channel": "cloud",
		"data": data,
	})
	if reply != nil {
		s.publishButtonClick(inst, msg, chatJID, contact, ts, reply)
	}
}

// nfmReply is the answer to an address message or a Flow, with response_json
// decoded when it is valid JSON.
func nfmReply(msg inboundMessage) map[string]any {
	if msg.Interactive == nil || msg.Interactive.NfmReply == nil {
		return nil
	}
	r := msg.Interactive.NfmReply
	out := map[string]any{"name": r.Name, "body": r.Body, "responseJson": r.ResponseJSON}
	var parsed any
	if json.Unmarshal([]byte(r.ResponseJSON), &parsed) == nil {
		out["response"] = parsed
	}
	return out
}

// whatsmeowInfoType is MessageInfo.Type as whatsmeow sets it: "media" or "text".
func whatsmeowInfoType(media *mediaObject) string {
	if media != nil {
		return "media"
	}
	return "text"
}

// buttonReply describes a tap on a reply button, a list row or a template quick
// reply. type uses the names the whatsmeow ButtonClick event uses.
func buttonReply(msg inboundMessage) map[string]any {
	if b := msg.Button; b != nil {
		return map[string]any{"type": "template_button_reply", "id": b.Payload, "title": b.Text}
	}
	if in := msg.Interactive; in != nil {
		if r := in.ButtonReply; r != nil {
			return map[string]any{"type": "buttons_response", "id": r.ID, "title": r.Title}
		}
		if r := in.ListReply; r != nil {
			return map[string]any{"type": "list_response", "id": r.ID, "title": r.Title}
		}
	}
	return nil
}

// publishButtonClick emits the ButtonClick event in the whatsmeow channel's
// shape, so a bot that branches on buttonId works on both channels.
func (s *Service) publishButtonClick(inst *instance_model.Instance, msg inboundMessage, chatJID string, contact webhookContact, ts time.Time, reply map[string]any) {
	phone := digits(msg.From)
	s.emit(inst, "buttonclick", map[string]any{
		"event": "ButtonClick", "instanceId": inst.Id, "instanceName": inst.Name, "channel": "cloud",
		"data": map[string]any{
			"buttonId": reply["id"], "buttonText": reply["title"], "type": reply["type"],
			"phone": phone, "jid": chatJID, "pushName": contact.Profile.Name,
			"messageId": msg.ID, "chat": chatJID, "fromMe": false, "timestamp": ts.Unix(),
			"extraData": reply, "bsuid": msg.FromUserID,
		},
	})
}

func (s *Service) publishReceipt(inst *instance_model.Instance, status inboundStatus, apiStatus, code, message string) {
	if s.events == nil || inst == nil {
		return
	}
	chatJID := ""
	switch {
	case strings.EqualFold(status.RecipientType, "group"):
		chatJID = status.RecipientID
	case strings.TrimSpace(status.RecipientID) != "":
		chatJID = phoneJID(status.RecipientID)
	}
	if chatJID == "" {
		chatJID = status.RecipientUserID
	}
	data := map[string]any{
		"key":    map[string]any{"remoteJid": chatJID, "fromMe": true, "id": status.ID},
		"status": apiStatus, "messageId": status.ID, "recipientId": status.RecipientID,
		"recipientUserId": status.RecipientUserID, "channel": "cloud",
	}
	if code != "" || message != "" {
		data["error"] = map[string]any{"code": code, "message": message}
	}
	// The same keys a whatsmeow Receipt event has. whatsmeow names a delivery
	// receipt "" and a read receipt "read"; other Cloud statuses keep only
	// status above.
	if status.RecipientParentUserID != "" {
		data["recipientParentUserId"] = status.RecipientParentUserID
	}
	if strings.EqualFold(status.RecipientType, "group") {
		data["recipientType"] = "group"
		data["groupId"] = status.RecipientID
		data["participant"] = status.RecipientParticipantID
	}
	// Billing and tracking: what Meta charged (or that it was free), and the
	// biz_opaque_callback_data echoed from the send.
	if len(status.Pricing) > 0 {
		data["pricing"] = status.Pricing
	}
	if len(status.Conversation) > 0 {
		data["conversation"] = status.Conversation
	}
	if status.BizOpaqueCallbackData != "" {
		data["bizOpaqueCallbackData"] = status.BizOpaqueCallbackData
	}
	if len(status.raw) > 0 {
		data["cloudStatus"] = status.raw
	}

	data["Chat"] = chatJID
	data["MessageIDs"] = []string{status.ID}
	data["IsFromMe"] = true
	switch apiStatus {
	case "Delivered":
		data["Type"] = ""
	case "Read":
		data["Type"] = "read"
	}
	data["Timestamp"] = parseCloudTimestamp(status.Timestamp).UTC().Format(time.RFC3339)
	s.emit(inst, "receipt", map[string]any{
		"event": "Receipt", "instanceId": inst.Id, "instanceName": inst.Name,
		"channel": "cloud", "data": data,
	})
}

func (s *Service) publishAccount(inst *instance_model.Instance, field string, value json.RawMessage) {
	if s.events == nil || inst == nil {
		return
	}
	event := "CloudAccountEvent"
	if strings.HasPrefix(field, "message_template") || strings.HasPrefix(field, "template_") {
		event = "Template"
	}
	var data any
	_ = json.Unmarshal(value, &data)
	s.emit(inst, strings.ToLower(event), map[string]any{
		"event": event, "instanceId": inst.Id, "instanceName": inst.Name,
		"channel": "cloud", "field": field, "data": data,
	})
}

func (s *Service) emit(inst *instance_model.Instance, queueSuffix string, payload map[string]any) {
	if inst != nil && (s.cfg == nil || s.cfg.WebhookIncludeToken) {
		payload["instanceToken"] = inst.Token
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	go s.events.CallWebhook(inst, strings.ToLower(inst.Id+"."+queueSuffix), data)
	// Like the whatsmeow channel, only hand off to the global queues when one is
	// on; SendToGlobalQueues checks again, but would cost a goroutine and a log
	// line per event otherwise.
	if s.cfg != nil && (s.cfg.AmqpGlobalEnabled || s.cfg.NatsGlobalEnabled) {
		if event, _ := payload["event"].(string); event != "" {
			go s.events.SendToGlobalQueues(event, data, inst.Id)
		}
	}
}

// RunMediaWorker starts the configured number of media download workers.
func (s *Service) RunMediaWorker(ctx context.Context) {
	workers := 2
	if s.cfg != nil && s.cfg.CloudAPIMediaWorkers > 0 {
		workers = s.cfg.CloudAPIMediaWorkers
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(3 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					s.runMediaBatch(ctx)
				}
			}
		}()
	}
	wg.Wait()
}

func (s *Service) runMediaBatch(ctx context.Context) {
	if pending, err := s.repo.CountPendingMediaJobs(); err == nil && s.observer != nil {
		s.observer.SetCloudMediaQueueDepth(pending)
	}
	jobs, err := s.repo.PendingMediaJobs(5)
	if err != nil {
		return
	}
	for i := range jobs {
		if ctx.Err() != nil {
			return
		}
		claimed, err := s.repo.ClaimMediaJob(jobs[i].ID)
		if err != nil || !claimed {
			continue
		}
		jobs[i].Status = "downloading"
		s.processMediaJob(ctx, &jobs[i])
	}
}

func (s *Service) processMediaJob(ctx context.Context, job *cloud_model.MediaJob) {
	_, token, err := s.credentialsToken(job.InstanceID)
	if err != nil {
		s.failMediaJob(job, err)
		return
	}
	inst, _ := s.instanceFor(job.InstanceID)
	data, info, err := s.downloadMedia(ctx, token, job.MediaID)
	if err != nil {
		s.failMediaJob(job, err)
		return
	}
	mime := firstNonEmpty(info.MimeType, job.MimeType)
	filename := safeMediaFilename(firstNonEmpty(job.Filename, info.ID), job.MessageID)
	url, err := s.storeInboundMedia(inst, job.MessageID, data, mime, filename)
	if err != nil {
		s.failMediaJob(job, err)
		return
	}
	if s.messages != nil {
		if row, err := s.messages.GetMessageByIDForInstance(job.InstanceID, job.MessageID); err == nil && row != nil {
			row.MediaUrl = url
			row.MediaMimetype = mime
			row.FileName = filename
			row.FileSize = int64(len(data))
			_ = s.messages.InsertMessage(*row)
		}
	}
	now := time.Now()
	job.Status = "stored"
	job.Attempts++
	job.LastError = ""
	job.CompletedAt = &now
	_ = s.repo.UpdateMediaJob(job)
	s.observeMedia(job.Status)
}

func (s *Service) failMediaJob(job *cloud_model.MediaJob, err error) {
	job.Attempts++
	job.LastError = err.Error()
	if job.Attempts >= 5 {
		job.Status = "failed"
	} else {
		job.Status = "retry"
		backoff := time.Duration(1<<job.Attempts) * time.Minute
		job.NextAttemptAt = time.Now().Add(backoff)
	}
	_ = s.repo.UpdateMediaJob(job)
	s.observeMedia(job.Status)
}

// StoreMedia is exposed for tests and future admin retry endpoints.
func (s *Service) StoreMedia(instance *instance_model.Instance, messageID string, data []byte, mime, filename string) (string, error) {
	return s.storeInboundMedia(instance, messageID, data, mime, filename)
}
