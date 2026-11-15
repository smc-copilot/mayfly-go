package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type octopProbeSourceFixture struct {
	state string
	at    time.Time
	err   error
}

func (f octopProbeSourceFixture) PageUsers(_ context.Context, id uint64, q *octopentity.BusinessQuery) (*octopdto.BusinessPage[octopentity.BizUser], error) {
	if id != 44 || q.PageNum != 1 || q.PageSize != 1 {
		return nil, errors.New("wrong target")
	}
	return &octopdto.BusinessPage[octopentity.BizUser]{Source: &octopentity.SourceMeta{Source: "octop_postgres", State: f.state, ReadAt: &f.at}}, f.err
}

type octopProbeAccessFixture bool

func (f octopProbeAccessFixture) AuthorizeOctopUserProbe(context.Context, entity.AppInstance) error {
	if !f {
		return errors.New("denied")
	}
	return nil
}

type octopProbeBindingFixture bool

func (f octopProbeBindingFixture) VerifyOctopProbeBinding(context.Context, entity.AppInstance) error {
	if !f {
		return errors.New("binding unavailable")
	}
	return nil
}
func TestOctopUserReadProbeRequiresFreshBoundRead(t *testing.T) {
	now := time.Now().UTC()
	legacy := uint64(44)
	instance := entity.AppInstance{ID: 7, LegacyOctopID: &legacy, MachineID: 2, ApplicationID: 1, AppVersion: "1", AdapterVersion: "1", CredentialRevision: 1}
	p := OctopUserReadProbe{Source: octopProbeSourceFixture{state: octopentity.SourceStateReady, at: now}, Access: octopProbeAccessFixture(true), Binding: octopProbeBindingFixture(true), Now: func() time.Time { return now }}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	rows, err := p.Discover(ctx, instance)
	if err != nil || len(rows) != 1 || rows[0].Code != "user.read" || rows[0].EvidenceRef == "" || rows[0].Enabled {
		t.Fatalf("ready %+v %v", rows, err)
	}
	p.Binding = octopProbeBindingFixture(false)
	if _, err = p.Discover(ctx, instance); err == nil {
		t.Fatal("unverified binding accepted")
	}
	p.Binding = octopProbeBindingFixture(true)
	p.Access = octopProbeAccessFixture(false)
	if _, err = p.Discover(ctx, instance); err == nil {
		t.Fatal("unauthorized probe accepted")
	}
	p.Access = octopProbeAccessFixture(true)
	p.Source = octopProbeSourceFixture{state: octopentity.SourceStateFailed, at: now}
	if _, err = p.Discover(ctx, instance); err == nil {
		t.Fatal("failed source accepted")
	}
	p.Source = octopProbeSourceFixture{state: octopentity.SourceStateReady, at: now.Add(time.Minute)}
	if _, err = p.Discover(ctx, instance); err == nil {
		t.Fatal("future timestamp accepted")
	}
}

type revokingProbeAccess struct{ calls int }

func (f *revokingProbeAccess) AuthorizeOctopUserProbe(context.Context, entity.AppInstance) error {
	f.calls++
	if f.calls > 1 {
		return errors.New("revoked")
	}
	return nil
}

type changingProbeBinding struct{ calls int }

func (f *changingProbeBinding) VerifyOctopProbeBinding(context.Context, entity.AppInstance) error {
	f.calls++
	if f.calls > 1 {
		return errors.New("binding changed")
	}
	return nil
}
func TestOctopProbeRejectsRevocationOrBindingChangeAfterRead(t *testing.T) {
	now := time.Now().UTC()
	legacy := uint64(44)
	item := entity.AppInstance{ID: 7, LegacyOctopID: &legacy, MachineID: 2, CredentialRevision: 1}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	source := octopProbeSourceFixture{state: octopentity.SourceStateReady, at: now}
	p := OctopUserReadProbe{Source: source, Access: &revokingProbeAccess{}, Binding: octopProbeBindingFixture(true), Now: func() time.Time { return now }}
	if _, err := p.Discover(ctx, item); err == nil {
		t.Fatal("revoked permission accepted")
	}
	p.Access = octopProbeAccessFixture(true)
	p.Binding = &changingProbeBinding{}
	if _, err := p.Discover(ctx, item); err == nil {
		t.Fatal("changed binding accepted")
	}
}
