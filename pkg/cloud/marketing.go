package cloud

import (
	"context"
	"encoding/json"
	"net/http"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
)

// MarketingMessagesStatus reports whether the WABA can use the Marketing
// Messages API (ELIGIBLE, ONBOARDED...). Sends with marketingMessages=true need
// ONBOARDED; onboarding itself happens in Meta's UI or Embedded Signup.
func (s *Service) MarketingMessagesStatus(ctx context.Context, inst *instance_model.Instance) (map[string]any, error) {
	c, token, err := s.credentialsToken(inst.Id)
	if err != nil {
		return nil, err
	}
	raw, err := s.client.Request(ctx, token, http.MethodGet, c.WABAID+"?fields=marketing_messages_onboarding_status", nil)
	if err != nil {
		return nil, MapGraphError(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return map[string]any{"status": out["marketing_messages_onboarding_status"], "wabaId": c.WABAID}, nil
}
