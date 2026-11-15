package application

import (
	"context"
	"errors"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type usageAccounts struct{}

func (usageAccounts) ActiveAccount(context.Context, uint64) error { return nil }

type usageResources struct{ full bool }

func (f usageResources) GetAccountResources(_ context.Context, _ uint64, out any) error {
	rows := []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	if f.full {
		rows = append(rows, sysentity.Resource{Code: "octop:event:base", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable})
	}
	*(out.(*[]sysentity.Resource)) = rows
	return nil
}

type usageInstance struct {
	denied bool
	legacy uint64
}

func (f usageInstance) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if f.denied {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: id, MachineID: 3, LegacyOctopID: &f.legacy}, nil
}

type usageEventReader struct {
	page  *octopdto.EventPage
	calls int
}

func (f *usageEventReader) Query(_ context.Context, q *octopentity.EventQuery) (*octopdto.EventPage, error) {
	f.calls++
	if q.InstanceId != 9 || q.PageSize != 1 {
		return nil, errors.New("incorrect scope")
	}
	return f.page, nil
}
func TestUsageCoverageRequiresDualPermissionAndNeverInventsZero(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	last := now.Add(-time.Minute)
	reader := &usageEventReader{page: &octopdto.EventPage{Gaps: []*octopdto.EventGap{{InstanceId: 9, SourceTable: octopentity.SourceTableUsageLog, Coverage: octopentity.GapNone, LastSuccessAt: &last}}}}
	policy := &UsageCoveragePolicy{Accounts: usageAccounts{}, Resources: usageResources{full: true}}
	svc := UsageCoverageService{Access: policy, Instances: usageInstance{legacy: 9}, Events: reader, Now: func() time.Time { return now }}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	out, err := svc.Read(ctx, 3)
	if err != nil || out.Status != "unknown" || out.Coverage != "reported_no_gap" || out.Quantity != nil || out.LastSuccessAt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	reader.page.Gaps[0].Coverage = octopentity.GapSourcePurged
	out, err = svc.Read(ctx, 3)
	if err != nil || out.Coverage != "partial" || out.Quantity != nil {
		t.Fatalf("%+v %v", out, err)
	}
	policy.Resources = usageResources{}
	if _, err = svc.Read(ctx, 3); err == nil || reader.calls != 2 {
		t.Fatal("missing source permission accepted")
	}
	policy.Resources = usageResources{full: true}
	svc.Instances = usageInstance{denied: true}
	if _, err = svc.Read(ctx, 3); err == nil || reader.calls != 2 {
		t.Fatal("instance ACL bypass")
	}
}
