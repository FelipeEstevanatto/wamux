// Package router sends the /user operations a Cloud API number supports (block
// list, profile "about" and picture) to the Cloud adapter, and everything else
// to the whatsmeow implementation, like pkg/message/router.
package router

import (
	"context"
	"net/http"

	"go.mau.fi/whatsmeow/types"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	cloud_service "github.com/felipeestevanatto/wamux/pkg/cloud"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	user_service "github.com/felipeestevanatto/wamux/pkg/user/service"
)

// cloudAccount is the part of the Cloud service the router uses.
type cloudAccount interface {
	BlockUsers(ctx context.Context, inst *instance_model.Instance, users []string) (cloud_service.BlockResult, error)
	UnblockUsers(ctx context.Context, inst *instance_model.Instance, users []string) (cloud_service.BlockResult, error)
	ListBlockedUsers(ctx context.Context, inst *instance_model.Instance) ([]cloud_service.BlockedUser, error)
	UpdateBusinessProfile(ctx context.Context, inst *instance_model.Instance, p cloud_service.BusinessProfile) error
	SetBusinessProfilePicture(ctx context.Context, inst *instance_model.Instance, data []byte) error
}

// Router implements user_service.UserService.
type Router struct {
	user_service.UserService
	cloud cloudAccount
	fetch func(url string) ([]byte, error)
}

var _ user_service.UserService = (*Router)(nil)

// New wraps service. cloud may be nil when the Cloud API is disabled.
func New(service user_service.UserService, cloud *cloud_service.Service) *Router {
	r := &Router{UserService: service, fetch: user_service.FetchProfilePicture}
	if cloud != nil {
		r.cloud = cloud
	}
	return r
}

func isCloud(inst *instance_model.Instance) bool {
	return inst != nil && channel.Normalize(inst.Integration) == channel.KindCloud
}

func (r *Router) cloudOrErr(op string) error {
	if r.cloud == nil {
		return &channel.NotImplementedError{Channel: channel.KindCloud, Op: op}
	}
	return nil
}

// jidOf names a Cloud user as a JID: the phone number when Meta gave one,
// otherwise the BSUID under the "bsuid" server.
func jidOf(u cloud_service.BlockedUser) types.JID {
	if u.WAID != "" {
		return types.NewJID(u.WAID, types.DefaultUserServer)
	}
	return types.JID{User: u.UserID, Server: "bsuid"}
}

// blocklist puts Cloud users in whatsmeow's shape, phone number (or BSUID) in PN.
func blocklist(users []cloud_service.BlockedUser) *types.Blocklist {
	out := &types.Blocklist{Items: make([]types.BlocklistItem, 0, len(users))}
	for _, u := range users {
		out.Items = append(out.Items, types.BlocklistItem{PN: jidOf(u), Active: true})
	}
	return out
}

// errNotApplied is returned when Meta refused every user in the request.
var errNotApplied = &cloud_service.APIError{
	Status: http.StatusUnprocessableEntity, Code: "cloud_block_not_applied",
	Message: "Meta did not apply the change to this user; only users who messaged the business in the last 24 hours can be blocked",
}

func (r *Router) BlockContact(data *user_service.BlockStruct, inst *instance_model.Instance) (*types.Blocklist, error) {
	if !isCloud(inst) {
		return r.UserService.BlockContact(data, inst)
	}
	if err := r.cloudOrErr("user/block"); err != nil {
		return nil, err
	}
	res, err := r.cloud.BlockUsers(context.Background(), inst, []string{data.Number})
	if err != nil {
		return nil, err
	}
	if len(res.Done) == 0 && len(res.Failed) > 0 {
		return nil, errNotApplied
	}
	return blocklist(res.Done), nil
}

func (r *Router) UnlockContact(data *user_service.BlockStruct, inst *instance_model.Instance) (*types.Blocklist, error) {
	if !isCloud(inst) {
		return r.UserService.UnlockContact(data, inst)
	}
	if err := r.cloudOrErr("user/unblock"); err != nil {
		return nil, err
	}
	res, err := r.cloud.UnblockUsers(context.Background(), inst, []string{data.Number})
	if err != nil {
		return nil, err
	}
	if len(res.Done) == 0 && len(res.Failed) > 0 {
		return nil, errNotApplied
	}
	return blocklist(res.Done), nil
}

func (r *Router) GetBlockList(inst *instance_model.Instance) (*types.Blocklist, error) {
	if !isCloud(inst) {
		return r.UserService.GetBlockList(inst)
	}
	if err := r.cloudOrErr("user/blocklist"); err != nil {
		return nil, err
	}
	users, err := r.cloud.ListBlockedUsers(context.Background(), inst)
	if err != nil {
		return nil, err
	}
	return blocklist(users), nil
}

// SetProfileStatus sets the profile's "about" text, the Cloud equivalent.
func (r *Router) SetProfileStatus(data *user_service.SetProfileStatusStruct, inst *instance_model.Instance) (bool, error) {
	if !isCloud(inst) {
		return r.UserService.SetProfileStatus(data, inst)
	}
	if err := r.cloudOrErr("user/profileStatus"); err != nil {
		return false, err
	}
	about := data.Status
	if err := r.cloud.UpdateBusinessProfile(context.Background(), inst, cloud_service.BusinessProfile{About: &about}); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Router) SetProfilePicture(data *user_service.SetProfilePictureStruct, inst *instance_model.Instance) (bool, error) {
	if !isCloud(inst) {
		return r.UserService.SetProfilePicture(data, inst)
	}
	if err := r.cloudOrErr("user/profilePicture"); err != nil {
		return false, err
	}
	image, err := r.fetch(data.Image)
	if err != nil {
		return false, err
	}
	if err := r.cloud.SetBusinessProfilePicture(context.Background(), inst, image); err != nil {
		return false, err
	}
	return true, nil
}
