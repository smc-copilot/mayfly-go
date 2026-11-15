package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

type auditFixture struct{ rows []entity.GroupAudit }

func (f auditFixture) ListGroupAudits(context.Context, uint64, uint64, int) ([]entity.GroupAudit, error) {
	return f.rows, nil
}

type auditAdmin bool

func (v auditAdmin) AuthorizeOperatorChange(context.Context) error {
	if !v {
		return errors.New("denied")
	}
	return nil
}

type auditInstances bool

func (v auditInstances) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if !v {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: id, MachineID: 1}, nil
}
func TestGroupAuditReadRequiresAdminAndInstanceACL(t *testing.T) {
	s := GroupAuditService{Admin: auditAdmin(true), Instances: auditInstances(true), Store: auditFixture{rows: []entity.GroupAudit{{ID: 1, GroupID: 4, ActorID: 7, Action: "mapping.add", InstanceID: 9, DetailDigest: "private", OccurredAt: time.Now()}}}}
	rows, err := s.List(context.Background(), 4, 0, 20)
	if err != nil || len(rows) != 1 || rows[0].InstanceID != 9 {
		t.Fatalf("audit %+v %v", rows, err)
	}
	s.Instances = auditInstances(false)
	if _, err = s.List(context.Background(), 4, 0, 20); err == nil {
		t.Fatal("unauthorized instance leaked")
	}
	s.Admin = auditAdmin(false)
	if _, err = s.List(context.Background(), 4, 0, 20); err == nil {
		t.Fatal("non-admin read audit")
	}
}
