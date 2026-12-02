package cloud

// Block list and business profile for a Cloud number: the Cloud equivalents of
// the /user block and profile routes (see pkg/user/router).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
)

// maxBlockBatch is Meta's limit of users per block or unblock request.
const maxBlockBatch = 1000

// BlockedUser is one entry of the block list or of a block/unblock result.
type BlockedUser struct {
	Input  string `json:"input,omitempty"`
	WAID   string `json:"waId,omitempty"`
	UserID string `json:"userId,omitempty"`
}

// BlockResult reports a block or unblock: Meta applies each user on its own, so
// some can fail while the rest succeed.
type BlockResult struct {
	Done   []BlockedUser    `json:"done"`
	Failed []map[string]any `json:"failed,omitempty"`
}

// blockEntry names a user by phone number, or by BSUID when it has letters.
func blockEntry(user string) map[string]any {
	user = strings.TrimSpace(user)
	if at := strings.IndexByte(user, '@'); at >= 0 {
		user = user[:at]
	}
	if strings.IndexFunc(user, unicode.IsLetter) >= 0 {
		return map[string]any{"user_id": user}
	}
	return map[string]any{"user": "+" + digits(user)}
}

// BlockUsers blocks users. Meta only allows blocking someone who messaged the
// business in the last 24 hours.
func (s *Service) BlockUsers(ctx context.Context, inst *instance_model.Instance, users []string) (BlockResult, error) {
	return s.changeBlockList(ctx, inst, http.MethodPost, "added_users", users)
}

// UnblockUsers unblocks users.
func (s *Service) UnblockUsers(ctx context.Context, inst *instance_model.Instance, users []string) (BlockResult, error) {
	return s.changeBlockList(ctx, inst, http.MethodDelete, "removed_users", users)
}

func (s *Service) changeBlockList(ctx context.Context, inst *instance_model.Instance, method, doneKey string, users []string) (BlockResult, error) {
	if len(users) == 0 {
		return BlockResult{}, &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "at least one user is required"}
	}
	if len(users) > maxBlockBatch {
		return BlockResult{}, &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "Meta accepts at most 1000 users per request"}
	}
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return BlockResult{}, err
	}
	entries := make([]map[string]any, 0, len(users))
	for _, u := range users {
		entries = append(entries, blockEntry(u))
	}
	raw, err := s.client.Request(ctx, token, method, c.PhoneNumberID+"/block_users", map[string]any{
		"messaging_product": "whatsapp", "block_users": entries,
	})
	if err != nil {
		return BlockResult{}, MapGraphError(err)
	}
	var resp struct {
		BlockUsers map[string]json.RawMessage `json:"block_users"`
	}
	_ = json.Unmarshal(raw, &resp)
	var result BlockResult
	var done []struct {
		Input  string `json:"input"`
		WAID   string `json:"wa_id"`
		UserID string `json:"user_id"`
	}
	_ = json.Unmarshal(resp.BlockUsers[doneKey], &done)
	for _, d := range done {
		result.Done = append(result.Done, BlockedUser{Input: d.Input, WAID: d.WAID, UserID: d.UserID})
	}
	_ = json.Unmarshal(resp.BlockUsers["failed_users"], &result.Failed)
	return result, nil
}

// ListBlockedUsers returns the whole block list, following Meta's cursors.
func (s *Service) ListBlockedUsers(ctx context.Context, inst *instance_model.Instance) ([]BlockedUser, error) {
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return nil, err
	}
	var out []BlockedUser
	after := ""
	// 64,000 users at 1,000 per page is the most Meta can hold.
	for page := 0; page < 64; page++ {
		q := url.Values{}
		q.Set("limit", strconv.Itoa(maxBlockBatch))
		if after != "" {
			q.Set("after", after)
		}
		raw, err := s.client.Request(ctx, token, http.MethodGet, c.PhoneNumberID+"/block_users?"+q.Encode(), nil)
		if err != nil {
			return out, MapGraphError(err)
		}
		var resp struct {
			Data []struct {
				WAID   string `json:"wa_id"`
				UserID string `json:"user_id"`
			} `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return out, err
		}
		for _, d := range resp.Data {
			out = append(out, BlockedUser{WAID: d.WAID, UserID: d.UserID})
		}
		if len(resp.Data) == 0 || resp.Paging.Next == "" || resp.Paging.Cursors.After == "" {
			break
		}
		after = resp.Paging.Cursors.After
	}
	return out, nil
}

// businessProfileFields are the profile fields WaMux reads and writes.
const businessProfileFields = "about,address,description,email,profile_picture_url,websites,vertical"

// BusinessProfile is the public profile of a Cloud number.
type BusinessProfile struct {
	About             *string  `json:"about,omitempty"`
	Address           *string  `json:"address,omitempty"`
	Description       *string  `json:"description,omitempty"`
	Email             *string  `json:"email,omitempty"`
	Websites          []string `json:"websites,omitempty"`
	Vertical          *string  `json:"vertical,omitempty"`
	ProfilePictureURL string   `json:"profilePictureUrl,omitempty"`
}

// GetBusinessProfile reads the profile.
func (s *Service) GetBusinessProfile(ctx context.Context, inst *instance_model.Instance) (BusinessProfile, error) {
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return BusinessProfile{}, err
	}
	raw, err := s.client.Request(ctx, token, http.MethodGet, c.PhoneNumberID+"/whatsapp_business_profile?fields="+businessProfileFields, nil)
	if err != nil {
		return BusinessProfile{}, MapGraphError(err)
	}
	var resp struct {
		Data []struct {
			About             *string  `json:"about"`
			Address           *string  `json:"address"`
			Description       *string  `json:"description"`
			Email             *string  `json:"email"`
			Websites          []string `json:"websites"`
			Vertical          *string  `json:"vertical"`
			ProfilePictureURL string   `json:"profile_picture_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || len(resp.Data) == 0 {
		return BusinessProfile{}, err
	}
	d := resp.Data[0]
	return BusinessProfile{
		About: d.About, Address: d.Address, Description: d.Description, Email: d.Email,
		Websites: d.Websites, Vertical: d.Vertical, ProfilePictureURL: d.ProfilePictureURL,
	}, nil
}

// UpdateBusinessProfile changes the fields that are set; nil fields are left as
// they are.
func (s *Service) UpdateBusinessProfile(ctx context.Context, inst *instance_model.Instance, p BusinessProfile) error {
	payload := map[string]any{"messaging_product": "whatsapp"}
	set := func(key string, v *string, max int) error {
		if v == nil {
			return nil
		}
		if len([]rune(*v)) > max {
			return &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: key + " is limited to " + strconv.Itoa(max) + " characters"}
		}
		payload[key] = *v
		return nil
	}
	for _, f := range []struct {
		key string
		v   *string
		max int
	}{{"about", p.About, 139}, {"address", p.Address, 256}, {"description", p.Description, 512}, {"email", p.Email, 128}, {"vertical", p.Vertical, 64}} {
		if err := set(f.key, f.v, f.max); err != nil {
			return err
		}
	}
	if p.Websites != nil {
		if len(p.Websites) > 2 {
			return &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "a business profile has at most 2 websites"}
		}
		payload["websites"] = p.Websites
	}
	if len(payload) == 1 {
		return &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "no profile field to update"}
	}
	return s.postBusinessProfile(ctx, inst, payload)
}

// SetBusinessProfilePicture uploads an image and makes it the profile picture.
func (s *Service) SetBusinessProfilePicture(ctx context.Context, inst *instance_model.Instance, data []byte) error {
	if len(data) == 0 {
		return &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "the image is empty"}
	}
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return err
	}
	mime := http.DetectContentType(data)
	if mime != "image/jpeg" && mime != "image/png" {
		return &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "the profile picture must be a JPEG or PNG image"}
	}
	handle, err := s.client.ResumableUpload(ctx, token, c.AppID, "profile"+map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}[mime], mime, data)
	if err != nil {
		return MapGraphError(err)
	}
	return s.postBusinessProfile(ctx, inst, map[string]any{
		"messaging_product": "whatsapp", "profile_picture_handle": handle,
	})
}

func (s *Service) postBusinessProfile(ctx context.Context, inst *instance_model.Instance, payload map[string]any) error {
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return err
	}
	if _, err := s.client.Request(ctx, token, http.MethodPost, c.PhoneNumberID+"/whatsapp_business_profile", payload); err != nil {
		return MapGraphError(err)
	}
	return nil
}
