package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

type approvalFixture struct{ record ApprovalRecord }

func (f approvalFixture) GetApproval(context.Context, string) (ApprovalRecord, error) {
	return f.record, nil
}
func TestApprovalCheckRequiresBoundApprovedRecord(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	plan := entity.OperationPlan{PlanID: "p", PlanHash: "hash", ApprovalPolicy: "policy"}
	c := ApprovalCheck{Reader: approvalFixture{record: ApprovalRecord{PlanID: "p", PlanHash: "other", State: "approved", Policy: "policy", ApproverID: 4, ExpiresAt: expires}}}
	if err := c.Check(context.Background(), "job", plan, "lease"); err == nil {
		t.Fatal("different plan hash approved")
	}
	c.Reader = approvalFixture{record: ApprovalRecord{PlanID: "p", PlanHash: "hash", State: "approved", Policy: "policy", ApproverID: 4, ExpiresAt: expires}}
	if err := c.Check(context.Background(), "job", plan, "lease"); err != nil {
		t.Fatal(err)
	}
}
