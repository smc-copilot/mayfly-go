package application

import (
	"context"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

type capabilityCheckFixture struct {
	view InstanceView
	caps []Capability
}

func (f capabilityCheckFixture) Instance(context.Context, uint64) (InstanceView, error) {
	return f.view, nil
}
func (f capabilityCheckFixture) Capabilities(context.Context, uint64) ([]Capability, error) {
	return f.caps, nil
}
func TestCapabilityCheckRequiresRegisteredWriteAndCurrentEvidence(t *testing.T) {
	def := actioncatalog.Definition{Code: "test", Version: "v1", SchemaRef: "schema", SchemaVersion: "v1", Capability: "user.write", Risk: "write"}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{def})
	if err != nil {
		t.Fatal(err)
	}
	fixture := capabilityCheckFixture{view: InstanceView{ID: 3, AdapterVersion: "a1"}, caps: []Capability{{Code: "user.write", SupportStatus: "supported", VerificationStatus: "ready", Enabled: true}}}
	p := entity.OperationPlan{InstanceID: 3, Action: "test", OperationVersion: "v1", AdapterVersion: "a1"}
	c := CapabilityCheck{Catalog: catalog, Registry: fixture}
	if err := c.Check(context.Background(), "j", p, "lease"); err != nil {
		t.Fatal(err)
	}
	fixture.caps[0].VerificationStatus = "stale"
	c.Registry = fixture
	if err := c.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("stale capability accepted")
	}
	p.AdapterVersion = "other"
	if err := c.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("adapter mismatch accepted")
	}
}
