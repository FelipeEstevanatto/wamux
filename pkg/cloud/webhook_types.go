package cloud

import "encoding/json"

// Typed payloads for the webhook fields Wamux understands. Keep unknown fields
// additive: Meta may add keys at any time, and the raw value is always retained
// in cloud_account_events.

type UserIDUpdateValue struct {
	WAID         string `json:"wa_id,omitempty"`
	OldUserID    string `json:"old_user_id,omitempty"`
	NewUserID    string `json:"new_user_id,omitempty"`
	UserID       string `json:"user_id,omitempty"`
	ParentUserID string `json:"parent_user_id,omitempty"`
	Timestamp    int64  `json:"timestamp,omitempty"`
}

type TemplateStatusUpdateValue struct {
	MessageTemplateID       string `json:"message_template_id,omitempty"`
	MessageTemplateName     string `json:"message_template_name,omitempty"`
	MessageTemplateLanguage string `json:"message_template_language,omitempty"`
	Event                   string `json:"event,omitempty"`
	Reason                  string `json:"reason,omitempty"`
	Category                string `json:"category,omitempty"`
	QualityScore            any    `json:"quality_score,omitempty"`
}

type TemplateCategoryUpdateValue struct {
	MessageTemplateID       string `json:"message_template_id,omitempty"`
	MessageTemplateName     string `json:"message_template_name,omitempty"`
	MessageTemplateLanguage string `json:"message_template_language,omitempty"`
	Category                string `json:"category,omitempty"`
}

type PhoneQualityUpdateValue struct {
	DisplayPhoneNumber string `json:"display_phone_number,omitempty"`
	QualityRating      string `json:"quality_rating,omitempty"`
	Event              string `json:"event,omitempty"`
	CurrentLimit       string `json:"current_limit,omitempty"`
}

type UserPreferencesValue struct {
	UserID          string `json:"user_id,omitempty"`
	WAID            string `json:"wa_id,omitempty"`
	MarketingOptOut *bool  `json:"marketing_opt_out,omitempty"`
}

type AccountAlertValue struct {
	AlertSeverity  string `json:"alert_severity,omitempty"`
	AlertType      string `json:"alert_type,omitempty"`
	AlertMessage   string `json:"alert_message,omitempty"`
	EntityID       string `json:"entity_id,omitempty"`
	EntityType     string `json:"entity_type,omitempty"`
	AlertStatus    string `json:"alert_status,omitempty"`
	AlertTimestamp string `json:"alert_timestamp,omitempty"`
}

type AccountReviewUpdateValue struct {
	AccountReviewStatus string `json:"account_review_status,omitempty"`
	AccountID           string `json:"account_id,omitempty"`
}

type BusinessCapabilityUpdateValue struct {
	BusinessID string `json:"business_id,omitempty"`
	Capability string `json:"capability,omitempty"`
	Status     string `json:"status,omitempty"`
}

type SecurityValue struct {
	Event       string `json:"event,omitempty"`
	Description string `json:"description,omitempty"`
}

type BusinessUsernameUpdateValue struct {
	BusinessID string `json:"business_id,omitempty"`
	Username   string `json:"username,omitempty"`
	Status     string `json:"status,omitempty"`
}

type PaymentConfigurationUpdateValue struct {
	WABAID    string `json:"waba_id,omitempty"`
	Status    string `json:"status,omitempty"`
	Message   string `json:"message,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// webhookMetadata identifies the business number a webhook is about.
type webhookMetadata struct {
	DisplayPhoneNumber string `json:"display_phone_number,omitempty"`
	PhoneNumberID      string `json:"phone_number_id,omitempty"`
}

// MessageEchoValue is smb_message_echoes: messages the business sent from the
// WhatsApp Business app on a coexistence number. Each echo is decoded twice (as
// an inboundMessage for its content, and as echoTarget for the recipient), so
// it is kept raw here.
type MessageEchoValue struct {
	MessagingProduct string            `json:"messaging_product,omitempty"`
	Metadata         webhookMetadata   `json:"metadata"`
	Contacts         []webhookContact  `json:"contacts,omitempty"`
	MessageEchoes    []json.RawMessage `json:"message_echoes,omitempty"`
}

// HistoryValue is one chunk of a coexistence history sync.
type HistoryValue struct {
	MessagingProduct string          `json:"messaging_product,omitempty"`
	Metadata         webhookMetadata `json:"metadata"`
	History          []historyChunk  `json:"history,omitempty"`
}

type historyChunk struct {
	Metadata struct {
		Phase      int `json:"phase"`
		ChunkOrder int `json:"chunk_order"`
		Progress   int `json:"progress"`
	} `json:"metadata"`
	Threads []historyThread `json:"threads,omitempty"`
	Errors  []webhookError  `json:"errors,omitempty"`
}

type historyThread struct {
	ID       string            `json:"id"`
	Messages []json.RawMessage `json:"messages,omitempty"`
}

// SmbAppStateSyncValue is the coexistence contact sync: the business app's
// contacts, then each later add or remove.
type SmbAppStateSyncValue struct {
	MessagingProduct string          `json:"messaging_product,omitempty"`
	Metadata         webhookMetadata `json:"metadata"`
	StateSync        []struct {
		Type    string `json:"type"`
		Action  string `json:"action"`
		Contact struct {
			FullName     string `json:"full_name"`
			FirstName    string `json:"first_name"`
			PhoneNumber  string `json:"phone_number"`
			UserID       string `json:"user_id"`
			ParentUserID string `json:"parent_user_id"`
			Username     string `json:"username"`
		} `json:"contact"`
		Metadata struct {
			Timestamp string `json:"timestamp"`
		} `json:"metadata"`
	} `json:"state_sync,omitempty"`
}

// knownWebhookFields is the coverage table. Fields that are deliberately
// deferred to the Groups/Calling/Flows programs are still known so they are
// stored as account events rather than reported as unknown.
var knownWebhookFields = map[string]struct{}{
	"messages": {}, "user_id_update": {}, "customer_identity_changed": {},
	"customer_number_changed": {}, "message_template_status_update": {},
	"message_template_quality_update": {}, "template_category_update": {},
	"message_template_components_update": {}, "phone_number_quality_update": {},
	"account_alerts": {}, "account_review_update": {}, "business_capability_update": {},
	"security": {}, "business_username_updates": {}, "user_preferences": {},
	"payment_configuration_update": {}, "partner_solutions": {}, "history": {},
	"smb_message_echoes": {}, "smb_app_state_sync": {}, "calls": {},
}

func isKnownWebhookField(field string) bool {
	_, ok := knownWebhookFields[field]
	return ok
}

// typedWebhookFields is the coverage table used by tests and future handler
// dispatch. "messages" has its own multi-part shape and is handled first.
var typedWebhookFields = map[string]any{
	"user_id_update":                     UserIDUpdateValue{},
	"customer_identity_changed":          CustomerIdentityChangedValue{},
	"customer_number_changed":            CustomerIdentityChangedValue{},
	"message_template_status_update":     TemplateStatusUpdateValue{},
	"message_template_quality_update":    TemplateQualityUpdateValue{},
	"template_category_update":           TemplateCategoryUpdateValue{},
	"message_template_components_update": TemplateComponentsUpdateValue{},
	"phone_number_quality_update":        PhoneQualityUpdateValue{},
	"account_alerts":                     AccountAlertValue{},
	"account_review_update":              AccountReviewUpdateValue{},
	"business_capability_update":         BusinessCapabilityUpdateValue{},
	"security":                           SecurityValue{},
	"business_username_updates":          BusinessUsernameUpdateValue{},
	"user_preferences":                   UserPreferencesValue{},
	"payment_configuration_update":       PaymentConfigurationUpdateValue{},
	"partner_solutions":                  PartnerSolutionsValue{},
	"history":                            HistoryValue{},
	"smb_message_echoes":                 SmbMessageEchoesValue{},
	"smb_app_state_sync":                 SmbAppStateSyncValue{},
	"calls":                              CallsValue{},
}

type CustomerIdentityChangedValue struct {
	WAID         string `json:"wa_id,omitempty"`
	UserID       string `json:"user_id,omitempty"`
	OldUserID    string `json:"old_user_id,omitempty"`
	NewUserID    string `json:"new_user_id,omitempty"`
	ParentUserID string `json:"parent_user_id,omitempty"`
	Timestamp    int64  `json:"timestamp,omitempty"`
}

type TemplateQualityUpdateValue = TemplateStatusUpdateValue
type TemplateComponentsUpdateValue = TemplateStatusUpdateValue

type PartnerSolutionsValue struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Status  string `json:"status,omitempty"`
	Event   string `json:"event,omitempty"`
	Details any    `json:"details,omitempty"`
}

type CallsValue struct {
	Calls []json.RawMessage `json:"calls,omitempty"`
}

type SmbMessageEchoesValue = MessageEchoValue
