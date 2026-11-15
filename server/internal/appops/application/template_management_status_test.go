package application

import (
	"context"
	"errors"
	"testing"
)

type templateStatusAccess bool

func (a templateStatusAccess) AuthorizeTemplateManagement(context.Context) error {
	if !a {
		return errors.New("denied")
	}
	return nil
}

type templateStatusConfig bool

func (c templateStatusConfig) TemplateMutationConfigured() bool { return bool(c) }
func TestTemplateStatusRequiresManagementPermission(t *testing.T) {
	s := TemplateManagementStatusService{Access: templateStatusAccess(false), Store: templateStatusConfig(false)}
	if _, err := s.Read(context.Background()); err == nil {
		t.Fatal("unprivileged status read")
	}
	s.Access = templateStatusAccess(true)
	out, err := s.Read(context.Background())
	if err != nil || out.WitnessConfigured {
		t.Fatalf("unconfigured %+v %v", out, err)
	}
}
