package message_handler

import (
	"errors"
	"github.com/felipeestevanatto/wamux/pkg/cloud/httperr"
	"io"
	"net/http"

	docmodels "github.com/felipeestevanatto/wamux/pkg/docmodels"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	message_service "github.com/felipeestevanatto/wamux/pkg/message/service"
	"github.com/gin-gonic/gin"
)

// Keep docmodels referenced so the import is not dropped: swag reads the Go
// source directly and needs the alias in scope on this file.
var _ = docmodels.Envelope{}

type MessageHandler interface {
	React(ctx *gin.Context)
	ChatPresence(ctx *gin.Context)
	SubscribePresence(ctx *gin.Context)
	MarkRead(ctx *gin.Context)
	MarkPlayed(ctx *gin.Context)
	DownloadMedia(ctx *gin.Context)
	GetMessageStatus(ctx *gin.Context)
	DeleteMessageEveryone(ctx *gin.Context)
	EditMessage(ctx *gin.Context)
	GetHistory(ctx *gin.Context)
	SearchHistory(ctx *gin.Context)
	HistoryCapabilities(ctx *gin.Context)
	ListChats(ctx *gin.Context)
	MarkChatRead(ctx *gin.Context)
	Contacts(ctx *gin.Context)
	SenderNames(ctx *gin.Context)
	ServeMedia(ctx *gin.Context)
	MediaDownloadLink(ctx *gin.Context)
	MediaPreview(ctx *gin.Context)
	DownloadStoredMedia(ctx *gin.Context)
}

type messageHandler struct {
	messageService message_service.MessageService
	// downloadSecret signs the links DownloadStoredMedia accepts.
	downloadSecret string
}

// React a message
// @Summary React a message
// @Description React to a message with support for fromMe field and participant field for group messages
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.ReactStruct true "React to a message with fromMe and participant fields"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageSend} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/react [post]
func (m *messageHandler) React(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.ReactStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if data.Reaction == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "message reaction is required"})
		return
	}

	message, err := m.messageService.React(data, instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": message})
}

// ChatPresence set chat presence
// @Summary Set chat presence
// @Description Set chat presence
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.ChatPresenceStruct true "Set chat presence"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageActionResult} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/presence [post]
func (m *messageHandler) ChatPresence(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.ChatPresenceStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if data.State == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "state is required"})
		return
	}

	ts, err := m.messageService.ChatPresence(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	responseData := gin.H{
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// SubscribePresence subscribe to a contact's presence (online / last-seen)
// @Summary Subscribe to a contact's presence
// @Description Subscribe to a contact's presence so the instance starts receiving Presence (online/offline/last-seen) webhook events for that number
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.SubscribePresenceStruct true "Number to subscribe presence for"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/subscribe [post]
func (m *messageHandler) SubscribePresence(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.SubscribePresenceStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if err := m.messageService.SubscribePresence(data, instance); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// MarkRead mark a message as read
// @Summary Mark a message as read
// @Description Mark a message as read
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.MarkReadStruct true "Mark a message as read"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageActionResult} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/markread [post]
func (m *messageHandler) MarkRead(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.MarkReadStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if len(data.Id) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	ts, err := m.messageService.MarkRead(data, instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	responseData := gin.H{
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// MarkPlayed mark an audio message as played (blue mic icon)
// @Summary Mark an audio message as played
// @Description Mark an audio message as played
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.MarkPlayedStruct true "Mark an audio message as played"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageActionResult} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/markplayed [post]
func (m *messageHandler) MarkPlayed(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.MarkPlayedStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if len(data.Id) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	ts, err := m.messageService.MarkPlayed(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	responseData := gin.H{
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// DownloadMedia download a media message (image, video, audio, document)
// @Summary Download media
// @Description Download the media content of a message (image, video, audio or document)
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.DownloadMediaStruct true "Download media"
// @Success 200 {object} docmodels.Envelope{data=docmodels.DownloadMedia} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/downloadmedia [post]
func (m *messageHandler) DownloadMedia(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.DownloadMediaStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	dataUrl, ts, err := m.messageService.DownloadMedia(data, instance, ctx.Request)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	responseData := gin.H{
		"base64":    dataUrl.String(),
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// GetMessageStatus get message status
// @Summary Get message status
// @Description Get message status
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.MessageStatusStruct true "Get message status"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageStatus} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/status [post]
func (m *messageHandler) GetMessageStatus(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.MessageStatusStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Id == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	message, ts, err := m.messageService.GetMessageStatus(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	responseData := gin.H{
		"result":    message,
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// DeleteMessageEveryone delete a message for everyone
// @Summary Delete a message for everyone
// @Description Delete a message for everyone
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.MessageStruct true "Delete a message for everyone"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageMutationResult} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/delete [post]
func (m *messageHandler) DeleteMessageEveryone(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.MessageStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}

	if data.MessageID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "messageId is required"})
		return
	}

	msgId, ts, err := m.messageService.DeleteMessageEveryone(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	responseData := gin.H{
		"messageId": msgId,
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// EditMessage edit a message
// @Summary Edit a message
// @Description Edit a message
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.EditMessageStruct true "Edit a message"
// @Success 200 {object} docmodels.Envelope{data=docmodels.MessageMutationResult} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /message/edit [post]
func (m *messageHandler) EditMessage(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.EditMessageStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}

	if data.Message == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
		return
	}

	if data.MessageID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "messageId is required"})
		return
	}

	msgId, ts, err := m.messageService.EditMessage(data, instance)
	if errors.Is(err, message_service.ErrEditExpired) {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": "whatsapp_edit_time_expired",
			"code":  "WHATSAPP_EDIT_TIME_EXPIRED",
		})
		return
	}
	if errors.Is(err, message_service.ErrEditRestricted) {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": "whatsapp_edit_restricted",
			"code":  "WHATSAPP_EDIT_RESTRICTED",
		})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	responseData := gin.H{
		"messageId": msgId,
		"timestamp": ts,
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// GetHistory reads a conversation back
// @Summary Get chat message history
// @Description Returns stored messages for one conversation, newest first. `chat` accepts a phone number or a full JID. Page backwards with `before` (the timestamp of the oldest message already seen). Requires DATABASE_SAVE_MESSAGES.
// @Tags Message
// @Produce json
// @Param chat query string true "Phone number or JID of the conversation"
// @Param limit query int false "Max messages (default 50, max 500)"
// @Param before query string false "Return messages strictly older than this timestamp (YYYY-MM-DD HH:MM:SS)"
// @Param after query string false "Only messages at or after this timestamp"
// @Param until query string false "Only messages at or before this timestamp"
// @Param type query string false "Only this message type (text, image, video, ...)"
// @Param from_me query bool false "Only sent (true) or received (false) messages"
// @Success 200 {object} docmodels.Envelope "Messages, newest first"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/history [get]
func (m *messageHandler) GetHistory(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	var query message_service.HistoryQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if query.Chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}

	page, err := m.messageService.GetHistory(&query, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":          "success",
		"contract_version": page.ContractVersion,
		"data":             page.Messages,
		"next_cursor":      page.NextCursor,
		"has_more":         page.HasMore,
	})
}

// SearchHistory finds text in one conversation or across the instance
// @Summary Search stored messages
// @Description Returns stored messages whose text contains `q`, ignoring case, newest first. Omit `chat` to search every conversation of the instance. Requires DATABASE_SAVE_MESSAGES.
// @Tags Message
// @Produce json
// @Param chat query string false "Phone number or JID of one conversation; omit to search the whole instance"
// @Param q query string true "Text to find (2 to 200 characters)"
// @Param limit query int false "Max messages (default 50, max 500)"
// @Param before query string false "Return messages strictly older than this timestamp (YYYY-MM-DD HH:MM:SS)"
// @Param after query string false "Only messages at or after this timestamp"
// @Param until query string false "Only messages at or before this timestamp"
// @Param type query string false "Only this message type (text, image, video, ...)"
// @Param from_me query bool false "Only sent (true) or received (false) messages"
// @Success 200 {object} docmodels.Envelope "Matching messages, newest first"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/history/search [get]
func (m *messageHandler) SearchHistory(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	var query message_service.HistorySearchQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if query.Chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}

	page, err := m.messageService.SearchHistory(&query, instance)
	if errors.Is(err, message_service.ErrInvalidHistorySearch) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":          "success",
		"contract_version": page.ContractVersion,
		"data":             page.Messages,
		"next_cursor":      page.NextCursor,
		"has_more":         page.HasMore,
	})
}

// HistoryCapabilities describes the pagination contract.
// @Summary Message history pagination capabilities
// @Description Returns the keyset cursor contract used by /chat/history and /chat/history/search.
// @Tags Message
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=message_service.HistoryCapabilities} "capabilities"
// @Router /chat/history/capabilities [get]
func (m *messageHandler) HistoryCapabilities(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": message_service.HistoryCapabilities{
			ContractVersion: message_service.HistoryCursorContractVersion,
			Pagination:      "keyset",
			Ordering:        []string{"timestamp:desc", "id:desc"},
			MaxPageSize:     500,
		},
	})
}

// MarkChatRead records how far a chat was read in the manager
// @Summary Mark a chat as read in the history
// @Description Moves the read position behind `unread_count` in GET /chat/chats. Nothing is sent to WhatsApp.
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.ChatReadStruct true "Chat and newest message seen"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/read [post]
func (m *messageHandler) MarkChatRead(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	data := &message_service.ChatReadStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.Chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}

	if err := m.messageService.MarkChatRead(data, instance); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// ListChats lists conversations with their newest message
// @Summary List conversations
// @Description Returns each conversation's newest stored message and its message count, most recent first. Requires DATABASE_SAVE_MESSAGES.
// @Tags Message
// @Produce json
// @Param limit query int false "Max conversations (default 50, max 500)"
// @Success 200 {object} docmodels.Envelope "Conversations"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/chats [get]
func (m *messageHandler) ListChats(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	var query struct {
		Limit int `form:"limit"`
	}
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	chats, err := m.messageService.ListChats(instance, query.Limit)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": chats})
}

// Contacts lists the instance's known contacts and groups with resolved names.
// @Summary List contacts
// @Description Known contacts and groups for the conversation picker, with best-effort display names. Requires DATABASE_SAVE_MESSAGES.
// @Tags Message
// @Produce json
// @Success 200 {object} docmodels.Envelope "Contacts"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/contacts [get]
func (m *messageHandler) Contacts(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	contacts, err := m.messageService.Contacts(instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": contacts})
}

// SenderNames maps a conversation's authors to display names (group threads).
// @Summary Conversation sender names
// @Description Maps each message sender (by JID user part) to a display name so a group thread can label who wrote each message.
// @Tags Message
// @Produce json
// @Param chat query string true "Phone number or JID of the conversation"
// @Success 200 {object} docmodels.Envelope "Map of sender user -> display name"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/senders [get]
func (m *messageHandler) SenderNames(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	chat := ctx.Query("chat")
	if chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}

	names, err := m.messageService.SenderNames(instance, chat)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": names})
}

// ServeMedia streams a message's locally stored attachment
// @Summary Serve a stored attachment
// @Description Streams the locally stored media for a message (used by the manager for previews). Requires DATABASE_SAVE_MESSAGES.
// @Tags Message
// @Produce application/octet-stream
// @Param messageId path string true "Message ID"
// @Success 200 {file} binary "Media bytes"
// @Failure 404 {object} docmodels.ErrorResponse "Media not found"
// @Router /chat/media/{messageId} [get]
func (m *messageHandler) ServeMedia(ctx *gin.Context) {
	getInstance := ctx.MustGet("instance")

	instance, ok := getInstance.(*instance_model.Instance)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}

	messageID := ctx.Param("messageId")
	if messageID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "messageId is required"})
		return
	}

	m.serveStoredMedia(ctx, messageID, instance)
}

func (m *messageHandler) serveStoredMedia(ctx *gin.Context, messageID string, instance *instance_model.Instance) {
	file, info, contentType, err := m.messageService.GetStoredMedia(messageID, instance)
	if err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "media not found"})
		return
	}
	defer file.Close()

	// Cap what a single request may stream, so a bug or a hand-placed file cannot
	// let one caller pull arbitrary bytes. This is WhatsApp's largest attachment:
	// the file streams from disk, so size costs no memory, and large files are the
	// ones served this way. ServeContent honours Range for video players.
	const maxServeBytes int64 = 2 << 30 // 2 GiB
	size := info.Size()
	if size > maxServeBytes {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "stored media exceeds the serving limit",
		})
		return
	}

	if contentType != "" {
		ctx.Header("Content-Type", contentType)
	}
	// A SectionReader bounds the range to [0, size): even if the file grows while
	// it is served, no more than the size at open time is read.
	http.ServeContent(ctx.Writer, ctx.Request, messageID, info.ModTime(), io.NewSectionReader(file, 0, size))
}

func NewMessageHandler(
	messageService message_service.MessageService,
	downloadSecret string,
) MessageHandler {
	return &messageHandler{
		messageService: messageService,
		downloadSecret: downloadSecret,
	}
}
