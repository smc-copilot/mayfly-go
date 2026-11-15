package application

import (
	"context"
	"errors"
)

type TemplateManagementAccess interface{ AuthorizeTemplateManagement(context.Context) error }
type TemplateManagementConfiguration interface{ TemplateMutationConfigured() bool }
type TemplateManagementStatusService struct {
	Access TemplateManagementAccess
	Store  TemplateManagementConfiguration
}
type TemplateManagementStatus struct {
	WitnessConfigured bool `json:"witnessConfigured"`
}

// Reports dependency configuration only; per-template write authority is checked separately.
func (s TemplateManagementStatusService) Read(ctx context.Context) (TemplateManagementStatus, error) {
	if s.Access == nil || s.Store == nil {
		return TemplateManagementStatus{}, errors.New("template status unavailable")
	}
	if err := s.Access.AuthorizeTemplateManagement(ctx); err != nil {
		return TemplateManagementStatus{}, err
	}
	configured := s.Store.TemplateMutationConfigured()
	if err := s.Access.AuthorizeTemplateManagement(ctx); err != nil {
		return TemplateManagementStatus{}, err
	}
	return TemplateManagementStatus{WitnessConfigured: configured}, nil
}
