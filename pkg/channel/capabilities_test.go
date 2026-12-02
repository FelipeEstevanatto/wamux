package channel

import "testing"

func TestCloudOptInFeaturesTurnOnCapabilities(t *testing.T) {
	base := CapabilitiesFor(KindCloud)
	if base.Groups || base.Calls || base.Flows {
		t.Fatalf("opt-in capabilities on by default: %+v", base)
	}
	got := base.WithCloudFeatures(CloudFeatures{Groups: true, Flows: true})
	if !got.Groups || got.Calls || !got.Flows {
		t.Fatalf("with groups+flows = %+v", got)
	}
	if !base.Reactions {
		t.Fatal("Cloud reactions are routed now and must stay advertised")
	}
	if note := CapabilityNote(KindCloud, "groups"); note == "" || note == "Cloud Groups API exists for Official Business Accounts; not implemented in WaMux" {
		t.Fatalf("groups note = %q", note)
	}
}
