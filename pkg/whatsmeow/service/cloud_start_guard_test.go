package whatsmeow_service

import (
	"errors"
	"testing"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	"github.com/felipeestevanatto/wamux/pkg/config"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/felipeestevanatto/wamux/pkg/safemap"
	"go.mau.fi/whatsmeow"
)

type oneInstanceRepo struct {
	fakeInstanceRepo
	instance *instance_model.Instance
}

func (r *oneInstanceRepo) GetInstanceByID(string) (*instance_model.Instance, error) {
	return r.instance, nil
}

// A Cloud API instance must never get a WhatsApp Web session: starting one
// paired a brand-new device for it.
func TestCloudInstanceNeverStartsAWhatsAppWebClient(t *testing.T) {
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	inst := &instance_model.Instance{Id: testInstanceID, Integration: string(channel.KindCloud)}
	t.Cleanup(func() { _ = logs.GetLogger(testInstanceID).Close() })
	svc := whatsmeowService{
		config:             &config.Config{},
		loggerWrapper:      logs,
		instanceRepository: &oneInstanceRepo{instance: inst},
		clientPointer:      safemap.New[*whatsmeow.Client](),
	}

	err := svc.StartInstance(testInstanceID)
	if !errors.Is(err, channel.ErrUnsupported) {
		t.Fatalf("StartInstance on a Cloud instance = %v, want unsupported_on_channel", err)
	}

	// StartClient returns before touching the store, which this service lacks.
	svc.StartClient(&ClientData{Instance: inst})
	if svc.clientPointer.Get(testInstanceID) != nil {
		t.Fatal("a WhatsApp Web client was created for a Cloud instance")
	}
}
