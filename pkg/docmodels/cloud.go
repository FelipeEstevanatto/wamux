package docmodels

// Request bodies of the Cloud API routes that the handlers bind into inline
// structs. Documentation only, like the rest of this package.

// CloudApp is the body of POST /cloud/apps and PUT /cloud/apps/{appId}.
type CloudApp struct {
	AppID        string `json:"appId" example:"1234567890"`
	AppSecret    string `json:"appSecret" example:"app-secret"`
	VerifyToken  string `json:"verifyToken" example:"my-verify-token"`
	GraphVersion string `json:"graphVersion,omitempty" example:"v27.0"`
}

// CloudPin is a six-digit two-step verification PIN.
type CloudPin struct {
	PIN string `json:"pin" example:"123456"`
}

// CloudMarkRead is the body of POST /cloud/read.
type CloudMarkRead struct {
	MessageID string `json:"messageId" example:"wamid.HBgM..."`
	// Also shows "typing..." to the user until the next message (up to 25 s).
	Typing bool `json:"typing,omitempty" example:"true"`
}

// CloudReconcile repairs a contact's identity history by hand.
type CloudReconcile struct {
	WaID        string `json:"waId,omitempty" example:"5511999999999"`
	OldBSUID    string `json:"oldBsuid,omitempty" example:"US.111"`
	NewBSUID    string `json:"newBsuid,omitempty" example:"US.222"`
	ParentBSUID string `json:"parentBsuid,omitempty"`
}

// CloudRequestCode asks Meta to send a verification code to a business number.
type CloudRequestCode struct {
	Method   string `json:"method" example:"SMS" enums:"SMS,VOICE"`
	Language string `json:"language" example:"pt_BR"`
}

// CloudVerifyCode confirms the code Meta sent.
type CloudVerifyCode struct {
	Code string `json:"code" example:"123456"`
}

// CloudCatalog is the body of POST /cloud/business/catalogs.
type CloudCatalog struct {
	Name string `json:"name" example:"Main catalog"`
}

// CloudEmbeddedSelect picks the WABA and number found by Embedded Signup.
type CloudEmbeddedSelect struct {
	State         string `json:"state" example:"b5f0..."`
	WABAID        string `json:"wabaId" example:"102030405060708"`
	PhoneNumberID string `json:"phoneNumberId" example:"112233445566778"`
}

// CloudCoexistenceSync is the body of POST /cloud/coexistence/sync.
type CloudCoexistenceSync struct {
	// contacts and/or history; both when omitted.
	Types []string `json:"types,omitempty" example:"contacts,history"`
}

// CloudImage is a picture to fetch from a URL.
type CloudImage struct {
	Image string `json:"image" example:"https://example.com/logo.jpg"`
}

// CloudData is the {"data": ...} wrapper most Cloud routes return.
type CloudData struct {
	Data interface{} `json:"data"`
}

// CloudGroupCreate is the body of POST /cloud/groups (CLOUD_GROUPS).
type CloudGroupCreate struct {
	Subject      string   `json:"subject" example:"Support"`
	Description  string   `json:"description,omitempty" example:"Customer support group"`
	Participants []string `json:"participants,omitempty" example:"5511999999999"`
}

// CloudParticipants lists group participants by phone number or BSUID.
type CloudParticipants struct {
	Participants []string `json:"participants" example:"5511999999999"`
}

// CloudAction is an action on a join request or a call.
type CloudAction struct {
	Action string                 `json:"action" example:"approve"`
	Extra  map[string]interface{} `json:"extra,omitempty"`
}

// CloudFlowSend is the body of POST /cloud/flows/{id}/send (CLOUD_FLOWS).
type CloudFlowSend struct {
	Number             string      `json:"number,omitempty" example:"5511999999999"`
	Recipient          string      `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType      string      `json:"recipientType,omitempty" example:"individual"`
	Header             string      `json:"header,omitempty"`
	Body               string      `json:"body" example:"Book your appointment"`
	Footer             string      `json:"footer,omitempty"`
	FlowToken          string      `json:"flowToken,omitempty"`
	FlowCTA            string      `json:"flowCta" example:"Book"`
	FlowAction         string      `json:"flowAction,omitempty" example:"navigate"`
	FlowActionPayload  interface{} `json:"flowActionPayload,omitempty"`
	FlowMessageVersion string      `json:"flowMessageVersion,omitempty" example:"3"`
}
