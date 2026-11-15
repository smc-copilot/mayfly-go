package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
)

// TemplatePlanReference binds one published immutable step to an operation plan.
type TemplatePlanReference struct {
	TemplateID       uint64
	TemplateVersion  string
	TemplateDigest   string
	TemplateStepID   string
	Action           string
	OperationVersion string
}
type TemplateReferenceService struct{ Templates *TemplateService }

// Check revalidates a fixed template reference immediately before execution.
func (s TemplateReferenceService) Check(ctx context.Context, _ string, plan entity.OperationPlan, _ string) error {
	ref, err := s.Resolve(ctx, plan.TemplateID, plan.TemplateVersion, plan.TemplateStepID)
	if err != nil {
		return err
	}
	if ref.TemplateDigest != plan.TemplateDigest || ref.Action != plan.Action || ref.OperationVersion != plan.OperationVersion {
		return errors.New("template plan reference changed")
	}
	return nil
}

func (s TemplateReferenceService) Resolve(ctx context.Context, id uint64, version, stepID string) (TemplatePlanReference, error) {
	if s.Templates == nil || s.Templates.Catalog == nil || stepID == "" {
		return TemplatePlanReference{}, errors.New("template reference unavailable")
	}
	row, err := s.Templates.GetVersion(ctx, id, version)
	if err != nil {
		return TemplatePlanReference{}, err
	}
	var steps []entity.TemplateStep
	if err = json.Unmarshal([]byte(row.StepsJSON), &steps); err != nil {
		return TemplatePlanReference{}, errors.New("invalid template version")
	}
	normalized, err := s.Templates.validateSteps(steps)
	if err != nil {
		return TemplatePlanReference{}, err
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return TemplatePlanReference{}, err
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if !bytes.Equal(raw, []byte(row.StepsJSON)) || digest != row.Digest || row.TemplateID != id || row.Version != version {
		return TemplatePlanReference{}, errors.New("template version integrity mismatch")
	}
	for _, step := range normalized {
		if step.ID == stepID {
			return TemplatePlanReference{TemplateID: id, TemplateVersion: version, TemplateDigest: digest, TemplateStepID: stepID, Action: step.Action, OperationVersion: step.ActionVersion}, nil
		}
	}
	return TemplatePlanReference{}, errors.New("template step missing")
}
