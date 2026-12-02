// Package handler exposes the Cloud API HTTP surface: Meta's public webhook,
// app administration, instance credential/registration/diagnostics endpoints
// and template management.
package handler

import (
	"errors"
	_ "github.com/felipeestevanatto/wamux/pkg/docmodels"
	user_service "github.com/felipeestevanatto/wamux/pkg/user/service"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/felipeestevanatto/wamux/pkg/audit"
	cloud_service "github.com/felipeestevanatto/wamux/pkg/cloud"
	cloud_calling "github.com/felipeestevanatto/wamux/pkg/cloud/calling"
	cloud_flows "github.com/felipeestevanatto/wamux/pkg/cloud/flows"
	cloud_groups "github.com/felipeestevanatto/wamux/pkg/cloud/groups"
	"github.com/felipeestevanatto/wamux/pkg/config"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc     *cloud_service.Service
	cfg     *config.Config
	flows   *cloud_flows.Handler
	groups  *cloud_groups.Handler
	calling *cloud_calling.Handler
}

func New(svc *cloud_service.Service, cfg *config.Config) *Handler {
	h := &Handler{svc: svc, cfg: cfg}
	if cfg != nil && cfg.CloudCallingEnabled && svc != nil {
		callSvc := cloud_calling.New(svc)
		_ = callSvc.Migrate()
		svc.AddWebhookHook(callSvc.HandleCloudChange)
		h.calling = cloud_calling.NewHandler(callSvc)
	}
	if cfg != nil && cfg.CloudGroupsEnabled && svc != nil {
		groupSvc := cloud_groups.New(svc)
		_ = groupSvc.Migrate()
		svc.AddWebhookHook(groupSvc.HandleCloudChange)
		h.groups = cloud_groups.NewHandler(groupSvc)
	}
	if cfg != nil && cfg.CloudFlowsEnabled && svc != nil {
		flowSvc := cloud_flows.New(svc)
		svc.AddWebhookHook(flowSvc.HandleCloudChange)
		h.flows = cloud_flows.NewHandler(flowSvc)
	}
	return h
}

// RegisterFeatureRoutes mounts the separate opt-in programs on an already
// authenticated Cloud router group.
func (h *Handler) RegisterFeatureRoutes(r *gin.RouterGroup) {
	if h == nil {
		return
	}
	if h.flows != nil {
		h.flows.RegisterRoutes(r.Group("/flows"))
	}
	if h.groups != nil {
		h.groups.RegisterRoutes(r.Group("/groups"))
	}
	if h.calling != nil {
		h.calling.RegisterRoutes(r.Group("/calling"))
	}
}

// RegisterPublicFeatureRoutes mounts signed feature callbacks. Each callback
// verifies Meta's signature itself.
func (h *Handler) RegisterPublicFeatureRoutes(eng *gin.Engine) {
	if h == nil {
		return
	}
	if h.flows != nil {
		h.flows.RegisterPublicRoutes(eng)
	}
}

// @Summary Verify the Meta webhook
// @Description Meta's GET challenge. Public: Meta calls it when the webhook is configured.
// @Tags Cloud API
// @Produce json
// @Param hub.mode query string false "hub.mode"
// @Param hub.verify_token query string false "hub.verify_token"
// @Param hub.challenge query string false "hub.challenge"
// @Param appId path string true "appId"
// @Success 200 {string} string "the hub.challenge"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 403 {object} docmodels.ErrorResponse "Bad token or signature"
// @Router /webhook/cloud [get]
// @Router /webhook/cloud/{appId} [get]
func (h *Handler) WebhookVerify(c *gin.Context) {
	mode := c.Query("hub.mode")
	token := c.Query("hub.verify_token")
	challenge := c.Query("hub.challenge")
	appID := c.Param("appId")
	if mode != "subscribe" {
		c.String(http.StatusBadRequest, "invalid mode")
		return
	}
	ok := false
	if appID != "" {
		ok = h.svc.VerifyTokenForApp(appID, token)
	} else {
		ok = h.svc.VerifyToken(token)
	}
	if !ok {
		c.String(http.StatusForbidden, "invalid token")
		return
	}
	c.String(http.StatusOK, challenge)
}

// @Summary Receive Meta webhooks
// @Description Public, authenticated by X-Hub-Signature-256 with the app secret. Unknown fields are stored and answered with 200.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param appId path string true "appId"
// @Param body body object true "Request body"
// @Success 200 {object} object "accepted"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 403 {object} docmodels.ErrorResponse "Bad token or signature"
// @Router /webhook/cloud [post]
// @Router /webhook/cloud/{appId} [post]
func (h *Handler) WebhookReceive(c *gin.Context) {
	defer func() {
		if r := recover(); r != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "webhook processing panic"})
		}
	}()
	limit := int64(4 << 20)
	if h.cfg != nil && h.cfg.CloudAPIMaxWebhookBytes > 0 {
		limit = h.cfg.CloudAPIMaxWebhookBytes
	}
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, limit+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if int64(len(data)) > limit {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "webhook payload too large"})
		return
	}
	err = h.svc.ReceiveWebhook(data, c.GetHeader("X-Hub-Signature-256"), c.Param("appId"))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	case errors.Is(err, cloud_service.ErrInvalidSignature):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
	case errors.Is(err, cloud_service.ErrUnknownApp):
		c.JSON(http.StatusNotFound, gin.H{"error": "unknown app"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// @Summary List Meta apps
// @Description Global key. Secrets are never returned.
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/apps [get]
func (h *Handler) ListApps(c *gin.Context) {
	apps, err := h.svc.Repository().ListApps()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": apps})
}

// @Summary Save a Meta app
// @Description Global key. Stores the app secret and verify token encrypted.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param appId path string true "appId"
// @Param body body docmodels.CloudApp true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/apps [post]
// @Router /cloud/apps/{appId} [put]
func (h *Handler) SaveApp(c *gin.Context) {
	var in struct {
		AppID        string `json:"appId"`
		AppSecret    string `json:"appSecret"`
		VerifyToken  string `json:"verifyToken"`
		GraphVersion string `json:"graphVersion"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if in.AppID == "" {
		in.AppID = c.Param("appId")
	}
	if err := h.svc.SaveApp(in.AppID, in.AppSecret, in.VerifyToken, in.GraphVersion); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("admin", "cloud.app.save", in.AppID, map[string]any{"graphVersion": in.GraphVersion})
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": gin.H{
		"appId": in.AppID, "graphVersion": in.GraphVersion,
		"appSecretSet": true, "verifyTokenSet": true,
	}})
}

// @Summary Delete a Meta app
// @Description Global key.
// @Tags Cloud API
// @Produce json
// @Param appId path string true "appId"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/apps/{appId} [delete]
func (h *Handler) DeleteApp(c *gin.Context) {
	appID := c.Param("appId")
	if err := h.svc.DeleteApp(appID); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("admin", "cloud.app.delete", appID, nil)
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary Get Cloud credentials
// @Description Non-secret credential status of the instance; the token is never returned.
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/credentials [get]
// @Router /cloud/credentials [get]
func (h *Handler) GetCredentials(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": h.svc.CredentialSummary(inst)})
}

// @Summary Set Cloud credentials
// @Description Write-only: stores the WABA, phone number id and access token (encrypted).
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body cloud_service.CredentialsInput true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/credentials [put]
// @Router /cloud/credentials [put]
func (h *Handler) SetCredentials(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in cloud_service.CredentialsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.SaveCredentials(inst.Id, in); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.credentials.update", inst.Id, map[string]any{
		"wabaId": in.WABAID, "phoneNumberId": in.PhoneNumberID,
	})
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": h.svc.CredentialSummary(inst)})
}

// @Summary Verify Cloud credentials
// @Description Checks the token and phone number against Meta and subscribes the app to the WABA.
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/verify [post]
// @Router /cloud/verify [post]
func (h *Handler) Verify(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	status, err := h.svc.Connect(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": status})
}

// @Summary Register the phone number
// @Description Registers the number for Cloud API with its two-step PIN.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body docmodels.CloudPin true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/register [post]
// @Router /cloud/register [post]
func (h *Handler) Register(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		PIN string `json:"pin"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	status, err := h.svc.Register(inst, in.PIN)
	if err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.phone.register", inst.Id, nil)
	c.JSON(http.StatusOK, gin.H{"data": status})
}

// @Summary Mark a message as read
// @Description Marks a received message as read, optionally showing a typing indicator.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body docmodels.CloudMarkRead true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/read [post]
// @Router /cloud/read [post]
func (h *Handler) MarkRead(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		MessageID string `json:"messageId"`
		Typing    bool   `json:"typing"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.MarkRead(c.Request.Context(), inst, in.MessageID, in.Typing); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary Cloud diagnostics
// @Description Checks token, registration, webhook subscription and recent webhooks.
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/diagnostics [get]
// @Router /cloud/diagnostics [get]
func (h *Handler) Diagnostics(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	diag, err := h.svc.Diagnostics(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": diag})
}

// @Summary List templates
// @Description Templates cached from Meta (synced by /cloud/templates/sync and template webhooks).
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/templates [get]
// @Router /cloud/templates [get]
// @Router /template [get]
func (h *Handler) ListTemplates(c *gin.Context) {
	inst, _ := c.MustGet("instance").(*instance_model.Instance)
	items, err := h.svc.ListTemplates(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// @Summary Sync templates
// @Description Pulls every template of the WABA from Meta.
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/templates/sync [post]
// @Router /cloud/templates/sync [post]
// @Router /template/sync [post]
func (h *Handler) SyncTemplates(c *gin.Context) {
	inst, _ := c.MustGet("instance").(*instance_model.Instance)
	items, err := h.svc.SyncTemplates(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// @Summary Create a template
// @Description Submits a template for Meta's review. Components are passed through.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body cloud_service.TemplateInput true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/templates [post]
// @Router /cloud/templates [post]
// @Router /template [post]
func (h *Handler) CreateTemplate(c *gin.Context) {
	inst, _ := c.MustGet("instance").(*instance_model.Instance)
	var in cloud_service.TemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item, err := h.svc.CreateTemplate(inst, in)
	if err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.template.create", inst.Id, map[string]any{"name": in.Name, "language": in.Language})
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// @Summary Update a template
// @Description Edits an existing template; Meta reviews it again.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param name path string true "name"
// @Param language path string true "language"
// @Param body body cloud_service.TemplateInput true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/templates/{name}/{language} [put]
// @Router /cloud/templates/{name}/{language} [put]
// @Router /template/{name}/{language} [put]
func (h *Handler) UpdateTemplate(c *gin.Context) {
	inst, _ := c.MustGet("instance").(*instance_model.Instance)
	var in cloud_service.TemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item, err := h.svc.UpdateTemplate(inst, c.Param("name"), c.Param("language"), in)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// @Summary Delete a template
// @Tags Cloud API
// @Produce json
// @Param name path string true "name"
// @Param language path string true "language"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/templates/{name}/{language} [delete]
// @Router /cloud/templates/{name}/{language} [delete]
// @Router /template/{name}/{language} [delete]
func (h *Handler) DeleteTemplate(c *gin.Context) {
	inst, _ := c.MustGet("instance").(*instance_model.Instance)
	if err := h.svc.DeleteTemplate(inst, c.Param("name"), c.Param("language")); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.template.delete", inst.Id, map[string]any{"name": c.Param("name")})
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

func writeError(c *gin.Context, err error) {
	var apiErr *cloud_service.APIError
	if errors.As(err, &apiErr) {
		body := gin.H{"error": apiErr.Code, "message": apiErr.Message}
		if len(apiErr.Details) > 0 {
			body["details"] = apiErr.Details
		}
		status := apiErr.Status
		if status == 0 {
			status = http.StatusInternalServerError
		}
		if apiErr.RetryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(apiErr.RetryAfter))
		}
		c.JSON(status, body)
		return
	}
	if strings.Contains(strings.ToLower(err.Error()), "required") {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

// @Summary Get a Cloud contact
// @Description A contact with its identity history (phone number, BSUIDs).
// @Tags Cloud API
// @Produce json
// @Param contactId path string true "contactId"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/contacts/{contactId} [get]
// @Router /cloud/contacts/{contactId} [get]
func (h *Handler) GetContact(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	detail, err := h.svc.ContactDetail(inst.Id, c.Param("contactId"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": detail})
}

// @Summary List identity events
// @Description BSUID and phone number changes Meta reported.
// @Tags Cloud API
// @Produce json
// @Param limit query string false "limit"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/identity-events [get]
// @Router /cloud/identity-events [get]
func (h *Handler) ListIdentityEvents(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	events, err := h.svc.ListIdentityEvents(inst.Id, limit)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": events})
}

// @Summary Reconcile a contact identity
// @Description Operator repair of a phone number / BSUID transition.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param contactId path string true "contactId"
// @Param body body docmodels.CloudReconcile true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/contacts/{contactId}/reconcile [post]
// @Router /cloud/contacts/{contactId}/reconcile [post]
func (h *Handler) ReconcileContact(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		WaID     string `json:"waId"`
		OldBSUID string `json:"oldBsuid"`
		NewBSUID string `json:"newBsuid"`
		Parent   string `json:"parentBsuid"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.ApplyIdentityUpdate(inst.Id, cloud_service.IdentityUpdate{
		WAID: in.WaID, OldBSUID: in.OldBSUID, NewBSUID: in.NewBSUID,
		ParentBSUID: in.Parent, EventType: "manual_reconcile",
	}); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.contact.reconcile", inst.Id, map[string]any{"waId": in.WaID})
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary List account events
// @Description Account, template, quality and coexistence webhooks as received.
// @Tags Cloud API
// @Produce json
// @Param field query string false "field"
// @Param limit query string false "limit"
// @Param offset query string false "offset"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/account-events [get]
// @Router /cloud/account-events [get]
func (h *Handler) ListAccountEvents(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	events, err := h.svc.ListAccountEvents(inst.Id, c.Query("field"), limit, offset)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": events})
}

// @Summary Get an account event
// @Tags Cloud API
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/account-events/{id} [get]
// @Router /cloud/account-events/{id} [get]
func (h *Handler) GetAccountEvent(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	event, err := h.svc.GetAccountEvent(inst.Id, c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": event})
}

// @Summary Get a template
// @Tags Cloud API
// @Produce json
// @Param name path string true "name"
// @Param language path string true "language"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/templates/{name}/{language} [get]
// @Router /cloud/templates/{name}/{language} [get]
func (h *Handler) GetTemplate(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	item, err := h.svc.GetTemplate(inst, c.Param("name"), c.Param("language"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// --- Business Management ----------------------------------------------------

// @Summary List the WABA's phone numbers
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/phone-numbers [get]
// @Router /cloud/business/phone-numbers [get]
func (h *Handler) ListBusinessPhoneNumbers(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	items, err := h.svc.ListBusinessPhoneNumbers(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// @Summary Get a business phone number
// @Tags Cloud API
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/phone-numbers/{id} [get]
// @Router /cloud/business/phone-numbers/{id} [get]
func (h *Handler) GetBusinessPhone(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	item, err := h.svc.GetBusinessPhone(inst, c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// @Summary Register a business phone number
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param id path string true "id"
// @Param body body docmodels.CloudPin true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/phone-numbers/{id}/register [post]
// @Router /cloud/business/phone-numbers/{id}/register [post]
func (h *Handler) RegisterBusinessPhone(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		PIN string `json:"pin"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.RegisterBusinessPhone(inst, c.Param("id"), in.PIN); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.business.phone.register", inst.Id, map[string]any{"phoneNumberId": c.Param("id")})
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary Deregister a business phone number
// @Tags Cloud API
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/phone-numbers/{id}/deregister [post]
// @Router /cloud/business/phone-numbers/{id}/deregister [post]
func (h *Handler) DeregisterBusinessPhone(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	if err := h.svc.DeregisterBusinessPhone(inst, c.Param("id")); err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.business.phone.deregister", inst.Id, map[string]any{"phoneNumberId": c.Param("id")})
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary Request a verification code
// @Description Meta sends a code by SMS or voice.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param id path string true "id"
// @Param body body docmodels.CloudRequestCode true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/phone-numbers/{id}/request-code [post]
// @Router /cloud/business/phone-numbers/{id}/request-code [post]
func (h *Handler) RequestBusinessCode(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		Method   string `json:"method"`
		Language string `json:"language"`
	}
	_ = c.ShouldBindJSON(&in)
	if err := h.svc.RequestBusinessCode(inst, c.Param("id"), in.Method, in.Language); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary Verify a verification code
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param id path string true "id"
// @Param body body docmodels.CloudVerifyCode true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/phone-numbers/{id}/verify-code [post]
// @Router /cloud/business/phone-numbers/{id}/verify-code [post]
func (h *Handler) VerifyBusinessCode(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.VerifyBusinessCode(inst, c.Param("id"), in.Code); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// @Summary Get the WABA
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/waba [get]
// @Router /cloud/business/waba [get]
func (h *Handler) GetBusinessWABA(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	item, err := h.svc.GetBusinessWABA(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// @Summary Get messaging analytics
// @Description Cached for two minutes.
// @Tags Cloud API
// @Produce json
// @Param start query string false "start"
// @Param end query string false "end"
// @Param granularity query string false "granularity"
// @Param phoneNumbers query string false "phoneNumbers"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/analytics [get]
// @Router /cloud/business/analytics [get]
func (h *Handler) GetBusinessAnalytics(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	raw, err := h.svc.GetBusinessAnalytics(inst, c.Query("start"), c.Query("end"), c.Query("granularity"), c.Query("phoneNumbers"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", raw)
}

// @Summary List catalogs
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/catalogs [get]
// @Router /cloud/business/catalogs [get]
func (h *Handler) ListBusinessCatalogs(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	items, err := h.svc.ListBusinessCatalogs(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// @Summary Create a catalog
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body docmodels.CloudCatalog true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/catalogs [post]
// @Router /cloud/business/catalogs [post]
func (h *Handler) CreateBusinessCatalog(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item, err := h.svc.CreateBusinessCatalog(inst, in.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.business.catalog.create", inst.Id, map[string]any{"name": in.Name})
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// @Summary List a catalog's products
// @Tags Cloud API
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/catalogs/{id}/products [get]
// @Router /cloud/business/catalogs/{id}/products [get]
func (h *Handler) ListBusinessProducts(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	items, err := h.svc.ListBusinessProducts(inst, c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// @Summary Create a product
// @Description Fields are passed to Meta's product API.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param id path string true "id"
// @Param body body object true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/catalogs/{id}/products [post]
// @Router /cloud/business/catalogs/{id}/products [post]
func (h *Handler) CreateBusinessProduct(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in map[string]any
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item, err := h.svc.CreateBusinessProduct(inst, c.Param("id"), in)
	if err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.business.product.create", inst.Id, map[string]any{"catalogId": c.Param("id")})
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// @Summary Deregister the phone number
// @Description Removes the number from Cloud API.
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/deregister [post]
// @Router /cloud/deregister [post]
func (h *Handler) Deregister(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	status, err := h.svc.Deregister(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.phone.deregister", inst.Id, nil)
	c.JSON(http.StatusOK, gin.H{"data": status})
}

// --- Embedded Signup --------------------------------------------------------

// @Summary Start Embedded Signup
// @Description Returns the Meta signup URL. coexistence onboards a number already used with the WhatsApp Business app.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param coexistence query string false "coexistence"
// @Param body body cloud_service.EmbeddedOptions true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/embedded/start [post]
// @Router /cloud/embedded/start [post]
func (h *Handler) StartEmbeddedSignup(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var opts cloud_service.EmbeddedOptions
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&opts); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	if c.Query("coexistence") == "true" {
		opts.Coexistence = true
	}
	start, err := h.svc.StartEmbeddedSignupWith(inst, opts)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": start})
}

// EmbeddedCallback is public because Meta redirects the browser here. The
// one-time state binds the result to the instance that started the flow.
// @Summary Embedded Signup callback
// @Description Public: Meta redirects the browser here with the code and the one-time state.
// @Tags Cloud API
// @Produce json
// @Param code query string false "code"
// @Param state query string false "state"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Router /cloud/embedded/callback [get]
func (h *Handler) EmbeddedCallback(c *gin.Context) {
	assets, err := h.svc.CompleteEmbeddedSignup(c.Query("code"), c.Query("state"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"state": c.Query("state"), "assets": assets}})
}

// @Summary List Embedded Signup assets
// @Description WABAs and phone numbers found for a finished signup.
// @Tags Cloud API
// @Produce json
// @Param state query string false "state"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/embedded/assets [get]
// @Router /cloud/embedded/assets [get]
func (h *Handler) EmbeddedAssets(c *gin.Context) {
	assets, err := h.svc.EmbeddedAssets(c.Query("state"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": assets})
}

// @Summary Select an Embedded Signup asset
// @Description Stores the chosen WABA and number as the instance's credentials.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body docmodels.CloudEmbeddedSelect true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/embedded/select [post]
// @Router /cloud/embedded/select [post]
func (h *Handler) SelectEmbeddedAsset(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		State         string `json:"state"`
		WABAID        string `json:"wabaId"`
		PhoneNumberID string `json:"phoneNumberId"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	status, err := h.svc.SelectEmbeddedAsset(inst, in.State, in.WABAID, in.PhoneNumberID)
	if err != nil {
		writeError(c, err)
		return
	}
	audit.Record("instance", "cloud.embedded.select", inst.Id, map[string]any{
		"wabaId": in.WABAID, "phoneNumberId": in.PhoneNumberID,
	})
	c.JSON(http.StatusOK, gin.H{"data": status})
}

// AdminDiagnostics lets an operator run doctor against an instance id without
// knowing that instance's token. It is mounted behind AuthAdmin.
// @Summary Cloud diagnostics for any instance
// @Description Global key. Same checks as /cloud/diagnostics.
// @Tags Cloud API
// @Produce json
// @Param instanceId path string true "instanceId"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/admin/instances/{instanceId}/diagnostics [get]
func (h *Handler) AdminDiagnostics(c *gin.Context) {
	inst, err := h.svc.ResolveInstance(c.Param("instanceId"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "instance not found"})
		return
	}
	diag, err := h.svc.Diagnostics(inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": diag})
}

// @Summary List WABAs
// @Tags Cloud API
// @Produce json
// @Param scope query string false "scope"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /instance/cloud/business/wabas [get]
// @Router /cloud/business/wabas [get]
func (h *Handler) ListBusinessWABAs(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	owned := c.DefaultQuery("scope", "owned") != "client"
	items, err := h.svc.ListBusinessWABAs(inst, owned)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// RequestCoexistenceSync asks Meta for the WhatsApp Business app's contacts
// and/or history on a coexistence number. Body: {"types":["contacts","history"]}
// (both when omitted).
// @Summary Request coexistence sync
// @Description Asks Meta for the WhatsApp Business app's contacts and/or history. Once per onboarding, within 24 hours of it.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body docmodels.CloudCoexistenceSync true "Request body"
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/coexistence/sync [post]
func (h *Handler) RequestCoexistenceSync(c *gin.Context) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return
	}
	var in struct {
		Types []string `json:"types"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&in); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	out, err := h.svc.RequestCoexistenceSync(c.Request.Context(), inst, in.Types)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) instance(c *gin.Context) (*instance_model.Instance, bool) {
	inst, ok := c.MustGet("instance").(*instance_model.Instance)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
	}
	return inst, ok
}

// GetBusinessProfile returns the number's public business profile.
// @Summary Get the business profile
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/profile [get]
func (h *Handler) GetBusinessProfile(c *gin.Context) {
	inst, ok := h.instance(c)
	if !ok {
		return
	}
	profile, err := h.svc.GetBusinessProfile(c.Request.Context(), inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": profile})
}

// UpdateBusinessProfile changes the fields present in the body: about, address,
// description, email, websites (at most 2) and vertical.
// @Summary Update the business profile
// @Description Only the fields sent change. about ≤139, address ≤256, description ≤512, email ≤128, at most 2 websites.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body cloud_service.BusinessProfile true "Request body"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/profile [post]
func (h *Handler) UpdateBusinessProfile(c *gin.Context) {
	inst, ok := h.instance(c)
	if !ok {
		return
	}
	var in cloud_service.BusinessProfile
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.UpdateBusinessProfile(c.Request.Context(), inst, in); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// SetBusinessProfilePicture sets the profile picture from {"image": "<url>"}
// (JPEG or PNG).
// @Summary Set the profile picture
// @Description Fetches a JPEG or PNG from a URL and uploads it through Meta's resumable upload.
// @Tags Cloud API
// @Accept json
// @Produce json
// @Param body body docmodels.CloudImage true "Request body"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/profile/picture [post]
func (h *Handler) SetBusinessProfilePicture(c *gin.Context) {
	inst, ok := h.instance(c)
	if !ok {
		return
	}
	var in struct {
		Image string `json:"image"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Image == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image is required"})
		return
	}
	data, err := user_service.FetchProfilePicture(in.Image)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.SetBusinessProfilePicture(c.Request.Context(), inst, data); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success"})
}

// MarketingMessagesStatus reports the WABA's Marketing Messages API onboarding.
// @Summary Marketing Messages API status
// @Description The WABA's onboarding status (ELIGIBLE, ONBOARDED...).
// @Tags Cloud API
// @Produce json
// @Success 200 {object} docmodels.CloudData "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 401 {object} docmodels.ErrorResponse "Missing or invalid apikey"
// @Router /cloud/marketing-messages/status [get]
func (h *Handler) MarketingMessagesStatus(c *gin.Context) {
	inst, ok := h.instance(c)
	if !ok {
		return
	}
	status, err := h.svc.MarketingMessagesStatus(c.Request.Context(), inst)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": status})
}
