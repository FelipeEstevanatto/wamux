package router

import (
	"context"
	"errors"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	cloud_service "github.com/felipeestevanatto/wamux/pkg/cloud"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	user_service "github.com/felipeestevanatto/wamux/pkg/user/service"
)

type fakeCloud struct {
	blocked, unblocked []string
	result             cloud_service.BlockResult
	list               []cloud_service.BlockedUser
	profile            *cloud_service.BusinessProfile
	picture            []byte
}

func (f *fakeCloud) BlockUsers(_ context.Context, _ *instance_model.Instance, users []string) (cloud_service.BlockResult, error) {
	f.blocked = append(f.blocked, users...)
	return f.result, nil
}

func (f *fakeCloud) UnblockUsers(_ context.Context, _ *instance_model.Instance, users []string) (cloud_service.BlockResult, error) {
	f.unblocked = append(f.unblocked, users...)
	return f.result, nil
}

func (f *fakeCloud) ListBlockedUsers(context.Context, *instance_model.Instance) ([]cloud_service.BlockedUser, error) {
	return f.list, nil
}

func (f *fakeCloud) UpdateBusinessProfile(_ context.Context, _ *instance_model.Instance, p cloud_service.BusinessProfile) error {
	f.profile = &p
	return nil
}

func (f *fakeCloud) SetBusinessProfilePicture(_ context.Context, _ *instance_model.Instance, data []byte) error {
	f.picture = data
	return nil
}

type fakeWeb struct {
	user_service.UserService
	called bool
}

func (f *fakeWeb) BlockContact(*user_service.BlockStruct, *instance_model.Instance) (*types.Blocklist, error) {
	f.called = true
	return &types.Blocklist{}, nil
}

var (
	cloudInst = &instance_model.Instance{Id: "c", Integration: string(channel.KindCloud)}
	webInst   = &instance_model.Instance{Id: "w", Integration: string(channel.KindWhatsAppWeb)}
)

func TestBlockListGoesToTheInstancesChannel(t *testing.T) {
	cloud, web := &fakeCloud{result: cloud_service.BlockResult{Done: []cloud_service.BlockedUser{{WAID: "5511888888888"}}}}, &fakeWeb{}
	r := &Router{UserService: web, cloud: cloud}

	list, err := r.BlockContact(&user_service.BlockStruct{Number: "5511888888888"}, cloudInst)
	if err != nil || web.called || len(cloud.blocked) != 1 || list.Items[0].PN.User != "5511888888888" {
		t.Fatalf("cloud block: %v web=%v cloud=%v", err, web.called, cloud.blocked)
	}
	if _, err := r.BlockContact(&user_service.BlockStruct{Number: "1"}, webInst); err != nil || !web.called {
		t.Fatal("web block did not reach whatsmeow")
	}

	cloud.list = []cloud_service.BlockedUser{{WAID: "1"}, {UserID: "US.2"}}
	got, _ := r.GetBlockList(cloudInst)
	if len(got.Items) != 2 || got.Items[1].PN.Server != "bsuid" {
		t.Fatalf("list = %+v", got)
	}
}

func TestBlockRefusedByMetaIsAnError(t *testing.T) {
	cloud := &fakeCloud{result: cloud_service.BlockResult{Failed: []map[string]any{{"input": "1"}}}}
	r := &Router{UserService: &fakeWeb{}, cloud: cloud}
	var apiErr *cloud_service.APIError
	if _, err := r.UnlockContact(&user_service.BlockStruct{Number: "1"}, cloudInst); !errors.As(err, &apiErr) || apiErr.Code != "cloud_block_not_applied" {
		t.Fatalf("err = %v", err)
	}
}

func TestProfileStatusAndPictureOnCloud(t *testing.T) {
	cloud := &fakeCloud{}
	r := &Router{UserService: &fakeWeb{}, cloud: cloud, fetch: func(string) ([]byte, error) { return []byte("img"), nil }}
	if ok, err := r.SetProfileStatus(&user_service.SetProfileStatusStruct{Status: "Open"}, cloudInst); !ok || err != nil || *cloud.profile.About != "Open" {
		t.Fatalf("status: %v %v", ok, err)
	}
	if ok, err := r.SetProfilePicture(&user_service.SetProfilePictureStruct{Image: "https://x"}, cloudInst); !ok || err != nil || string(cloud.picture) != "img" {
		t.Fatalf("picture: %v %v", ok, err)
	}
	if _, err := New(&fakeWeb{}, nil).GetBlockList(cloudInst); !errors.Is(err, channel.ErrNotImplemented) {
		t.Fatalf("no adapter: %v", err)
	}
}
