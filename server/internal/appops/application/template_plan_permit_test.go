package application

import (
	"context"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestTemplateWritePermitBoundAndSingleUse(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if err := AuthorizeTemplatePlanWrite(ctx, "p", "write"); err == nil {
		t.Fatal("unminted permit accepted")
	}
	permit := withTemplateWritePermit(ctx, "p", 7)
	if err := AuthorizeTemplatePlanWrite(permit, "other", "write"); err == nil {
		t.Fatal("wrong plan accepted")
	}
	if err := AuthorizeTemplatePlanWrite(permit, "p", "read"); err == nil {
		t.Fatal("wrong operation accepted")
	}
	if err := AuthorizeTemplatePlanWrite(permit, "p", "write"); err != nil {
		t.Fatal(err)
	}
	if err := AuthorizeTemplatePlanWrite(permit, "p", "write"); err == nil {
		t.Fatal("permit reused")
	}
	different := contextx.WithLoginAccount(withTemplateWritePermit(ctx, "p", 7), &model.LoginAccount{Id: 8})
	if err := AuthorizeTemplatePlanWrite(different, "p", "write"); err == nil {
		t.Fatal("different actor accepted")
	}
}
