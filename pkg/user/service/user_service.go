package user_service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/felipeestevanatto/wamux/pkg/avatarcache"
	"github.com/felipeestevanatto/wamux/pkg/safemap"
	"golang.org/x/sync/singleflight"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/felipeestevanatto/wamux/pkg/ssrf"
	"github.com/felipeestevanatto/wamux/pkg/utils"
	whatsmeow_service "github.com/felipeestevanatto/wamux/pkg/whatsmeow/service"
	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// avatarRequestTimeout bounds POST /user/avatar so clients (e.g. Chatwoot at 12s)
// get a clear HTTP error instead of a hung connection waiting for the ~75s IQ default.
const avatarRequestTimeout = 8 * time.Second

// clientReadyWait is the max time to wait after StartInstance before failing.
const clientReadyWait = 2 * time.Second

// profileNameTimeout bounds the account-level profile-name IQ so POST
// /user/profileName can never hang (issue #176).
const profileNameTimeout = 15 * time.Second

// profilePictureHTTPClient bounds downloads of user-supplied profile-picture URLs.
// It is SSRF-guarded: avatar URLs come from the request and must not be able to
// reach loopback/private/link-local hosts. See pkg/ssrf.
var profilePictureHTTPClient = ssrf.DefaultClient(30 * time.Second)

// userInfoRequestTimeout bounds the usync IQ on POST /user/info.
const userInfoRequestTimeout = 10 * time.Second

// pictureURLEnrichBudget is the total wall-clock budget for best-effort PictureURL
// enrichment after usync (shared across all users in the response).
const pictureURLEnrichBudget = 5 * time.Second

// ErrAvatarRateLimited tells the caller to back off profile-picture queries.
var ErrAvatarRateLimited = errors.New("avatar rate limit exceeded")

type UserService interface {
	GetUser(ctx context.Context, data *CheckUserStruct, instance *instance_model.Instance) (*UserCollection, error)
	CheckUser(data *CheckUserStruct, instance *instance_model.Instance) (*CheckUserCollection, error)
	GetAvatar(ctx context.Context, data *GetAvatarStruct, instance *instance_model.Instance) (*types.ProfilePictureInfo, error)
	GetContacts(instance *instance_model.Instance) ([]ContactInfo, error)
	SaveContact(data *SaveContactStruct, instance *instance_model.Instance) error
	GetPrivacy(instance *instance_model.Instance) (types.PrivacySettings, error)
	SetPrivacy(data *PrivacyStruct, instance *instance_model.Instance) (*types.PrivacySettings, error)
	BlockContact(data *BlockStruct, instance *instance_model.Instance) (*types.Blocklist, error)
	UnlockContact(data *BlockStruct, instance *instance_model.Instance) (*types.Blocklist, error)
	GetBlockList(instance *instance_model.Instance) (*types.Blocklist, error)
	SetProfilePicture(data *SetProfilePictureStruct, instance *instance_model.Instance) (bool, error)
	SetProfileName(data *SetProfileNameStruct, instance *instance_model.Instance) (bool, error)
	SetProfileStatus(data *SetProfileStatusStruct, instance *instance_model.Instance) (bool, error)
	ResolveLid(data *ResolveLidStruct, instance *instance_model.Instance) (*ResolveLidResult, error)
}

type userService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	loggerWrapper    *logger_wrapper.LoggerManager

	// Concurrent misses for the same contact collapse into one WhatsApp query.
	// The process-wide answer cache lives in pkg/avatarcache so the event loop
	// can invalidate it when a picture changes.
	avatarFetch singleflight.Group
}

type ContactInfo struct {
	Jid          string `json:"Jid"`
	Found        bool   `json:"Found"`
	FirstName    string `json:"FirstName"`
	FullName     string `json:"FullName"`
	PushName     string `json:"PushName"`
	BusinessName string `json:"BusinessName"`
}

type UserInfo struct {
	VerifiedName *types.VerifiedName
	Status       string
	PictureID    string
	PictureURL   string
	Devices      []types.JID
	LID          *string // The local ID (if available)
}

type UserCollection struct {
	Users map[types.JID]UserInfo
}

type User struct {
	Query        string
	IsInWhatsapp bool
	JID          string
	RemoteJID    string
	LID          *string
	VerifiedName string
}

type CheckUserCollection struct {
	Users []User
}

type CheckUserStruct struct {
	Number    []string `json:"number" example:"5511999999999"`
	FormatJid *bool    `json:"formatJid,omitempty" example:"false"`
}

type GetAvatarStruct struct {
	Number  string `json:"number" example:"5511999999999"`
	Preview bool   `json:"preview" example:"false"`
}

type BlockStruct struct {
	Number string `json:"number" example:"5511999999999"`
}

type SetProfilePictureStruct struct {
	Image string `json:"image" example:"data:image/jpeg;base64,/9j/4AAQSkZJRgABAQ..."`
}

type SetProfileNameStruct struct {
	Name string `json:"name" example:"Minha Loja"`
}

type SetProfileStatusStruct struct {
	Status string `json:"status" example:"Disponivel para atendimento"`
}

type ResolveLidStruct struct {
	Lid      string `json:"lid" example:"1234567890@lid"`
	GroupJid string `json:"groupJid,omitempty" example:"120363000000000000@g.us"`
}

type ResolveLidResult struct {
	Lid         string `json:"lid"`
	PhoneNumber string `json:"phoneNumber"`
	JID         string `json:"jid"`
}

type PrivacyStruct struct {
	GroupAdd     types.PrivacySetting `json:"groupAdd" example:"all"`
	LastSeen     types.PrivacySetting `json:"lastSeen" example:"contacts"`
	Status       types.PrivacySetting `json:"status" example:"contacts"`
	Profile      types.PrivacySetting `json:"profile" example:"all"`
	ReadReceipts types.PrivacySetting `json:"readReceipts" example:"all"`
	CallAdd      types.PrivacySetting `json:"callAdd" example:"all"`
	Online       types.PrivacySetting `json:"online" example:"all"`
}

func (u *userService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return u.ensureClientConnectedCtx(context.Background(), instanceId)
}

func (u *userService) ensureClientConnectedCtx(ctx context.Context, instanceId string) (*whatsmeow.Client, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	client := u.clientPointer.Get(instanceId)
	u.loggerWrapper.GetLogger(instanceId).LogInfo("[%s] Checking client connection status - Client exists: %v", instanceId, client != nil)

	if client == nil {
		u.loggerWrapper.GetLogger(instanceId).LogInfo("[%s] No client found, attempting to start new instance", instanceId)
		err := u.whatsmeowService.StartInstance(instanceId)
		if err != nil {
			u.loggerWrapper.GetLogger(instanceId).LogError("[%s] Failed to start instance: %v", instanceId, err)
			return nil, errors.New("no active session found")
		}

		u.loggerWrapper.GetLogger(instanceId).LogInfo("[%s] Instance started, waiting up to %s for connection...", instanceId, clientReadyWait)
		client, err = u.waitForClientReady(ctx, instanceId, clientReadyWait)
		if err != nil {
			u.loggerWrapper.GetLogger(instanceId).LogError("[%s] New client validation failed: %v", instanceId, err)
			return nil, errors.New("no active session found")
		}
	} else if !client.IsConnected() {
		u.loggerWrapper.GetLogger(instanceId).LogError("[%s] Existing client is disconnected - Connected status: %v",
			instanceId,
			client.IsConnected())
		return nil, errors.New("client disconnected")
	}

	u.loggerWrapper.GetLogger(instanceId).LogInfo("[%s] Client successfully validated - Connected: %v", instanceId, client.IsConnected())
	return client, nil
}

func (u *userService) waitForClientReady(ctx context.Context, instanceId string, maxWait time.Duration) (*whatsmeow.Client, error) {
	deadline := time.Now().Add(maxWait)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		client := u.clientPointer.Get(instanceId)
		if client != nil && client.IsConnected() {
			return client, nil
		}
		if time.Now().After(deadline) {
			return nil, errors.New("client not ready within wait window")
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for client: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func (u *userService) GetUser(ctx context.Context, data *CheckUserStruct, instance *instance_model.Instance) (*UserCollection, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	client, err := u.ensureClientConnectedCtx(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	var jids []types.JID
	for _, arg := range data.Number {
		jid, ok := utils.ParseJID(arg)
		if !ok {
			return nil, errors.New("invalid phone number")
		}
		jid = utils.CanonicalJID(jid).ToNonAD()
		// Usync is more reliable on PN JIDs; resolve @lid via store when possible.
		if jid.Server == types.HiddenUserServer && client.Store.LIDs != nil {
			if pn, lidErr := client.Store.LIDs.GetPNForLID(ctx, jid); lidErr == nil && !pn.IsEmpty() {
				u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Resolved LID %s to PN %s for usync", instance.Id, jid, pn)
				jid = utils.CanonicalJID(pn).ToNonAD()
			}
		}
		jids = append(jids, jid)
	}

	usyncCtx, cancel := context.WithTimeout(ctx, userInfoRequestTimeout)
	defer cancel()
	resp, err := client.GetUserInfo(usyncCtx, jids)
	if err != nil {
		return nil, err
	}

	uc := new(UserCollection)
	uc.Users = make(map[types.JID]UserInfo)

	enrichDeadline := time.Now().Add(pictureURLEnrichBudget)
	skipPictureEnrich := false

	for jid, whatsmeowInfo := range resp {
		// Consultar LID Store para obter LID associado ao JID
		var lidStr *string
		if client.Store.LIDs != nil {
			if lid, err := client.Store.LIDs.GetLIDForPN(ctx, jid); err == nil && !lid.IsEmpty() {
				lidString := fmt.Sprintf("%v", lid)
				lidStr = &lidString
			}
		}

		pictureURL := ""
		if !skipPictureEnrich && whatsmeowInfo.PictureID != "" {
			remaining := time.Until(enrichDeadline)
			if remaining <= 0 {
				skipPictureEnrich = true
				u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] PictureURL enrich budget exhausted; skipping remaining users", instance.Id)
			} else {
				pic, picErr := u.fetchProfilePicture(ctx, client, jid, true, remaining)
				if picErr != nil {
					u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to enrich PictureURL for %s: %v", instance.Id, jid, picErr)
					if errors.Is(picErr, whatsmeow.ErrIQRateOverLimit) {
						skipPictureEnrich = true
						u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Stopping PictureURL enrich after rate-overlimit", instance.Id)
					}
				} else if pic != nil {
					pictureURL = pic.URL
				}
			}
		}

		// Converter para nossa estrutura UserInfo que inclui LID
		info := UserInfo{
			VerifiedName: whatsmeowInfo.VerifiedName,
			Status:       whatsmeowInfo.Status,
			PictureID:    whatsmeowInfo.PictureID,
			PictureURL:   pictureURL,
			Devices:      whatsmeowInfo.Devices,
			LID:          lidStr,
		}
		uc.Users[jid] = info
	}

	return uc, nil
}

func (u *userService) CheckUser(data *CheckUserStruct, instance *instance_model.Instance) (*CheckUserCollection, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	// Set formatJid to false by default for CheckUser
	formatJid := false
	if data.FormatJid != nil {
		formatJid = *data.FormatJid
	}

	// First attempt with the requested formatJid setting
	uc, shouldRetry := u.performCheckUser(client, data.Number, formatJid, instance.Id)
	if !shouldRetry {
		return uc, nil
	}

	// If formatJid was true and we got false results, retry with formatJid=false
	if formatJid {
		u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Some users not found with formatJid=true, retrying with formatJid=false", instance.Id)
		ucRetry, _ := u.performCheckUser(client, data.Number, false, instance.Id)

		// Merge results: use retry results for users that weren't found in first attempt
		return u.mergeCheckUserResults(uc, ucRetry), nil
	}

	return uc, nil
}

// performCheckUser executes the actual user check with specified formatJid
func (u *userService) performCheckUser(client *whatsmeow.Client, numbers []string, formatJid bool, instanceId string) (*CheckUserCollection, bool) {
	// Use centralized function to prepare numbers for WhatsApp check
	phoneNumbers, err := utils.PrepareNumbersForWhatsAppCheck(numbers, &formatJid)
	if err != nil {
		u.loggerWrapper.GetLogger(instanceId).LogWarn("[%s] Failed to prepare numbers for WhatsApp check: %v", instanceId, err)
		return nil, false
	}

	resp, err := client.IsOnWhatsApp(context.Background(), phoneNumbers)
	if err != nil {
		u.loggerWrapper.GetLogger(instanceId).LogError("[%s] Failed to check users on WhatsApp: %v", instanceId, err)
		return nil, false
	}

	uc := new(CheckUserCollection)
	shouldRetry := false

	for _, item := range resp {
		// Consultar LID Store para obter LID associado ao JID
		var lidStr *string
		if client.Store.LIDs != nil {
			if lid, err := client.Store.LIDs.GetLIDForPN(context.TODO(), item.JID); err == nil && !lid.IsEmpty() {
				lidString := fmt.Sprintf("%v", lid)
				lidStr = &lidString
			}
		}

		// Determine the RemoteJID to use for messaging
		remoteJID := item.Query // Default to original query
		if item.IsIn {
			// When user exists on WhatsApp, use the JID returned by WhatsApp
			remoteJID = fmt.Sprintf("%v", item.JID)
		} else if formatJid {
			// If user not found and we used formatJid=true, we should retry with formatJid=false
			shouldRetry = true
		}

		if item.VerifiedName != nil {
			var msg = User{
				Query:        item.Query,
				IsInWhatsapp: item.IsIn,
				JID:          fmt.Sprintf("%v", item.JID),
				RemoteJID:    remoteJID,
				LID:          lidStr,
				VerifiedName: item.VerifiedName.Details.GetVerifiedName(),
			}
			uc.Users = append(uc.Users, msg)
		} else {
			var msg = User{
				Query:        item.Query,
				IsInWhatsapp: item.IsIn,
				JID:          fmt.Sprintf("%v", item.JID),
				RemoteJID:    remoteJID,
				LID:          lidStr,
				VerifiedName: "",
			}
			uc.Users = append(uc.Users, msg)
		}
	}

	return uc, shouldRetry
}

// mergeCheckUserResults merges results from two CheckUser attempts
// Priority: if a user is found in retry (formatJid=false), use that result
func (u *userService) mergeCheckUserResults(original, retry *CheckUserCollection) *CheckUserCollection {
	if retry == nil {
		return original
	}

	// Create a map of retry results by original query for quick lookup
	retryMap := make(map[string]User)
	for _, user := range retry.Users {
		retryMap[user.Query] = user
	}

	// Merge results
	merged := &CheckUserCollection{}
	for _, originalUser := range original.Users {
		if retryUser, exists := retryMap[originalUser.Query]; exists && retryUser.IsInWhatsapp && !originalUser.IsInWhatsapp {
			// Use retry result if it found the user and original didn't
			merged.Users = append(merged.Users, retryUser)
		} else {
			// Use original result
			merged.Users = append(merged.Users, originalUser)
		}
	}

	return merged
}

// fetchProfilePicture requests a profile picture URL for jid.
// Never pass ExistingID here: when the picture is unchanged whatsmeow returns
// nil with no error and no URL.
func (u *userService) fetchProfilePicture(parent context.Context, client *whatsmeow.Client, jid types.JID, preview bool, timeout time.Duration) (*types.ProfilePictureInfo, error) {
	jid = utils.CanonicalJID(jid).ToNonAD()
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	pic, err := client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{
		Preview: preview,
	})
	if err != nil {
		return nil, fmt.Errorf("get profile picture for %s: %w", jid, err)
	}
	return pic, nil
}

// ResolveLid resolves the phone number mapped to a LID (Linked Identity, "xxxx@lid").
// This only reads whatsmeow's local LID store: the WhatsApp protocol has no
// server query for LID->PN (only the inverse, PN->LID, is supported). The
// mapping is only known locally after it has been received passively (e.g.
// a message from that LID, or a group with LID-based participants). As a
// best-effort fallback, when a groupJid is provided and the mapping is
// missing, a fresh GetGroupInfo on that group can populate it, since group
// participant lists include the phone number for LID participants.
func (u *userService) ResolveLid(data *ResolveLidStruct, instance *instance_model.Instance) (*ResolveLidResult, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	lidJID, ok := utils.ParseJID(data.Lid)
	if !ok || lidJID.Server != types.HiddenUserServer {
		return nil, errors.New("invalid lid")
	}

	if client.Store.LIDs == nil {
		return nil, errors.New("lid store unavailable")
	}

	ctx := context.Background()

	pn, err := client.Store.LIDs.GetPNForLID(ctx, lidJID)
	if err != nil {
		return nil, err
	}

	if pn.IsEmpty() && data.GroupJid != "" {
		groupJID, ok := utils.ParseJID(data.GroupJid)
		if !ok || groupJID.Server != types.GroupServer {
			return nil, errors.New("invalid groupJid")
		}

		u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] No cached phone number for lid %s, refreshing group %s as fallback", instance.Id, lidJID, groupJID)

		if _, groupErr := client.GetGroupInfo(ctx, groupJID); groupErr != nil {
			u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to refresh group %s for lid fallback: %v", instance.Id, groupJID, groupErr)
		} else if pn, err = client.Store.LIDs.GetPNForLID(ctx, lidJID); err != nil {
			return nil, err
		}
	}

	if pn.IsEmpty() {
		return nil, errors.New("no phone number mapping found for this lid")
	}

	return &ResolveLidResult{
		Lid:         lidJID.String(),
		PhoneNumber: pn.User,
		JID:         pn.String(),
	}, nil
}

func (u *userService) GetAvatar(ctx context.Context, data *GetAvatarStruct, instance *instance_model.Instance) (*types.ProfilePictureInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	client, err := u.ensureClientConnectedCtx(ctx, instance.Id)

	if err != nil {
		return nil, err
	}

	// 🔒 FIX: Verificar se o cliente está conectado antes de fazer a requisição
	if !client.IsConnected() {
		return nil, errors.New("client is not connected to WhatsApp")
	}

	// 🔒 FIX: Verificar se o cliente está autenticado
	if !client.IsLoggedIn() {
		return nil, errors.New("client is not logged in to WhatsApp")
	}

	jid, ok := utils.ParseJID(data.Number)
	if !ok {
		return nil, errors.New("invalid phone number")
	}
	// Profile picture IQ is a RAW node (Target=jid). CreateJID/ParseJID may
	// prefix "+" which WhatsApp does not accept on this path — same class of
	// bug as typing/receipts (see utils.CanonicalJID).
	jid = utils.CanonicalJID(jid).ToNonAD()
	// Prefer PN JID when the store knows the mapping for @lid.
	if jid.Server == types.HiddenUserServer && client.Store.LIDs != nil {
		if pn, lidErr := client.Store.LIDs.GetPNForLID(ctx, jid); lidErr == nil && !pn.IsEmpty() {
			u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Resolved LID %s to PN %s for avatar", instance.Id, jid, pn)
			jid = utils.CanonicalJID(pn).ToNonAD()
		}
	}

	if pic, hit, missing := avatarcache.Get(instance.Id, jid, data.Preview); hit {
		if missing {
			return nil, errors.New("no profile picture found")
		}
		u.loggerWrapper.GetLogger(instance.Id).LogDebug("[%s] avatar cache hit for %s", instance.Id, jid.String())
		return pic, nil
	}
	if !avatarcache.Allow(instance.Id, time.Now()) {
		return nil, ErrAvatarRateLimited
	}

	// Singleflight has no eviction; this key is only held for the duration of
	// one WhatsApp query.
	cacheKey := fmt.Sprintf("%s|%s|%t", instance.Id, jid.String(), data.Preview)
	value, err, _ := u.avatarFetch.Do(cacheKey, func() (any, error) {
		u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Requesting avatar for JID: %s, Preview: %v", instance.Id, jid, data.Preview)
		pic, err := u.fetchProfilePicture(ctx, client, jid, data.Preview, avatarRequestTimeout)
		if err != nil {
			// Do not cache a transient failure as "no picture".
			return nil, err
		}
		if pic == nil {
			avatarcache.SetMiss(instance.Id, jid, data.Preview)
			return nil, nil
		}
		avatarcache.Set(instance.Id, jid, data.Preview, pic)
		return pic, nil
	})
	if err != nil {
		u.loggerWrapper.GetLogger(instance.Id).LogError("[%s] GetProfilePictureInfo failed: %v", instance.Id, err)
		return nil, err
	}
	pic, ok := value.(*types.ProfilePictureInfo)
	if !ok || pic == nil {
		return nil, errors.New("no profile picture found")
	}
	u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Got avatar %s", instance.Id, pic.URL)
	return pic, nil
}

func (u *userService) GetContacts(instance *instance_model.Instance) ([]ContactInfo, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	contacts, err := client.Store.Contacts.GetAllContacts(context.Background())
	if err != nil {
		return nil, err
	}

	var contactsArray []ContactInfo

	for jid, contact := range contacts {
		contactsArray = append(contactsArray, ContactInfo{
			Jid:          jid.String(),
			Found:        contact.Found,
			FirstName:    contact.FirstName,
			FullName:     contact.FullName,
			PushName:     contact.PushName,
			BusinessName: contact.BusinessName,
		})
	}

	return contactsArray, nil

}

func (u *userService) GetPrivacy(instance *instance_model.Instance) (types.PrivacySettings, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return types.PrivacySettings{}, err
	}

	privacy := client.GetPrivacySettings(context.Background())

	return privacy, nil
}

func (u *userService) SetPrivacy(data *PrivacyStruct, instance *instance_model.Instance) (*types.PrivacySettings, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	privacySettings := []struct {
		name  types.PrivacySettingType
		value types.PrivacySetting
	}{
		{types.PrivacySettingTypeGroupAdd, data.GroupAdd},
		{types.PrivacySettingTypeLastSeen, data.LastSeen},
		{types.PrivacySettingTypeStatus, data.Status},
		{types.PrivacySettingTypeProfile, data.Profile},
		{types.PrivacySettingTypeReadReceipts, data.ReadReceipts},
		{types.PrivacySettingTypeCallAdd, data.CallAdd},
		{types.PrivacySettingTypeOnline, data.Online},
	}

	for _, setting := range privacySettings {
		_, err := client.SetPrivacySetting(context.Background(), setting.name, setting.value)
		if err != nil {
			return nil, err
		}
	}

	privacy := client.GetPrivacySettings(context.Background())

	return &privacy, nil
}

func (u *userService) BlockContact(data *BlockStruct, instance *instance_model.Instance) (*types.Blocklist, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	jid, ok := utils.ParseJID(data.Number)
	if !ok {
		return nil, errors.New("invalid phone number")
	}

	// An empty dhash asks the server for the updated list. A matching hash
	// comes back with no list, which would change this response.
	resp, err := client.UpdateBlocklist(context.Background(), jid, events.BlocklistChangeActionBlock, "")
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (u *userService) UnlockContact(data *BlockStruct, instance *instance_model.Instance) (*types.Blocklist, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	jid, ok := utils.ParseJID(data.Number)
	if !ok {
		return nil, errors.New("invalid phone number")
	}

	resp, err := client.UpdateBlocklist(context.Background(), jid, events.BlocklistChangeActionUnblock, "")
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (u *userService) GetBlockList(instance *instance_model.Instance) (*types.Blocklist, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	// whatsmeow now accepts an optional server-side cache hash (dhash): when it
	// is non-empty and the list is unchanged the server returns no <list> and
	// this returns (nil, nil). We pass "" to always fetch the full list, which
	// keeps the endpoint's existing semantics.
	resp, err := client.GetBlocklist(context.Background(), "")
	if err != nil {
		return nil, err
	}

	return resp, nil
}

// maxProfilePictureBytes caps a profile picture download. The bytes are held in
// memory, and the URL comes from the caller.
const maxProfilePictureBytes = 16 << 20

func fetchProfilePicture(url string) ([]byte, error) {
	resp, err := profilePictureHTTPClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch image from URL: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch image from URL: status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxProfilePictureBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read image data: %v", err)
	}
	if len(data) > maxProfilePictureBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxProfilePictureBytes)
	}
	return data, nil
}

func (u *userService) SetProfilePicture(data *SetProfilePictureStruct, instance *instance_model.Instance) (bool, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return false, err
	}

	filedata, err := fetchProfilePicture(data.Image)
	if err != nil {
		return false, err
	}

	_, err = client.SetGroupPhoto(context.Background(), types.EmptyJID, filedata)
	if err != nil {
		return false, err
	}

	return true, nil
}

func (u *userService) SetProfileName(data *SetProfileNameStruct, instance *instance_model.Instance) (bool, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return false, err
	}

	// Changing the account's own profile name is an account-level IQ
	// (xmlns urn:xmpp:whatsapp:account), NOT a group rename. The previous
	// implementation called SetGroupName with types.EmptyJID, so the IQ was
	// addressed to a non-existent group and the handler hung waiting for a
	// reply that never came (issue #176).
	//
	// whatsmeow has no public SetProfileName, so send the same IQ the official
	// clients use. It is bound by a timeout so a missing reply can never block
	// the HTTP request indefinitely.
	ctx, cancel := context.WithTimeout(context.Background(), profileNameTimeout)
	defer cancel()

	node := waBinary.Node{
		Tag: "iq",
		Attrs: waBinary.Attrs{
			"id":    client.GenerateMessageID(),
			"type":  "set",
			"to":    types.ServerJID.String(),
			"xmlns": "urn:xmpp:whatsapp:account",
		},
		Content: []waBinary.Node{{
			Tag: "profile",
			Content: []waBinary.Node{{
				Tag:     "name",
				Content: []byte(data.Name),
			}},
		}},
	}

	if err := client.DangerousInternals().SendNode(ctx, node); err != nil {
		return false, err
	}

	return true, nil
}

func (u *userService) SetProfileStatus(data *SetProfileStatusStruct, instance *instance_model.Instance) (bool, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return false, err
	}

	// whatsmeow now takes a structured SetStatusInput (optional text, emoji and
	// duration) instead of a bare string.
	err = client.SetStatusMessage(context.Background(), types.SetStatusInput{Text: &data.Status})
	if err != nil {
		return false, err
	}

	return true, nil
}

func NewUserService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	loggerWrapper *logger_wrapper.LoggerManager,
) UserService {
	return &userService{
		clientPointer:    clientPointer,
		whatsmeowService: whatsmeowService,
		loggerWrapper:    loggerWrapper,
	}
}

// FetchProfilePicture downloads a profile picture from a URL through the same
// guarded client and size limit the WhatsApp Web path uses. The Cloud path
// (pkg/user/router) reuses it.
func FetchProfilePicture(url string) ([]byte, error) { return fetchProfilePicture(url) }
