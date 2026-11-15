package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mayfly-go/internal/appops/domain/entity"
	"regexp"
	"sort"
	"strings"
)

var templateVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

type TemplateAuthorizer interface {
	AuthorizePublish(context.Context, uint64) error
}
type TemplateReadAuthorizer interface {
	AuthorizeRead(context.Context, uint64) error
}
type TemplateCatalog interface {
	ValidateStep(entity.TemplateStep) error
}
type TemplateVersionStore interface {
	InsertVersion(context.Context, entity.TemplateVersion) error
	GetVersion(context.Context, uint64, string) (entity.TemplateVersion, error)
}
type TemplateService struct {
	Authorizer TemplateAuthorizer
	Catalog    TemplateCatalog
	Store      TemplateVersionStore
}

func (s TemplateService) GetVersion(ctx context.Context, id uint64, version string) (entity.TemplateVersion, error) {
	authorizer, ok := s.Authorizer.(TemplateReadAuthorizer)
	if !ok || s.Store == nil || id == 0 || !templateVersionPattern.MatchString(version) {
		return entity.TemplateVersion{}, errors.New("template read unavailable")
	}
	if err := authorizer.AuthorizeRead(ctx, id); err != nil {
		return entity.TemplateVersion{}, err
	}
	return s.Store.GetVersion(ctx, id, version)
}

// Publish stores a new immutable definition; it never creates or executes a Job.
func (s TemplateService) Publish(ctx context.Context, id uint64, version string, steps []entity.TemplateStep) (entity.TemplateVersion, error) {
	if s.Store == nil {
		return entity.TemplateVersion{}, errors.New("template storage unavailable")
	}
	result, err := s.Preview(ctx, id, version, steps)
	if err != nil {
		return entity.TemplateVersion{}, err
	}
	if err = s.Store.InsertVersion(ctx, result); err != nil {
		return entity.TemplateVersion{}, err
	}
	return result, nil
}

// Preview validates the same trusted contracts as Publish without persistence.
func (s TemplateService) Preview(ctx context.Context, id uint64, version string, steps []entity.TemplateStep) (entity.TemplateVersion, error) {
	if s.Authorizer == nil || s.Catalog == nil || id == 0 || !templateVersionPattern.MatchString(version) {
		return entity.TemplateVersion{}, errors.New("invalid publication request")
	}
	if err := s.Authorizer.AuthorizePublish(ctx, id); err != nil {
		return entity.TemplateVersion{}, err
	}
	normalized, err := s.validateSteps(steps)
	if err != nil {
		return entity.TemplateVersion{}, err
	}
	content, err := json.Marshal(normalized)
	if err != nil {
		return entity.TemplateVersion{}, err
	}
	digest := sha256.Sum256(content)
	return entity.TemplateVersion{TemplateID: id, Version: version, StepsJSON: string(content), Digest: hex.EncodeToString(digest[:])}, nil
}
func (s TemplateService) validateSteps(steps []entity.TemplateStep) ([]entity.TemplateStep, error) {
	if len(steps) == 0 {
		return nil, errors.New("empty template")
	}
	normalized := make([]entity.TemplateStep, len(steps))
	index := map[string]int{}
	for i, step := range steps {
		if step.ID == "" || strings.TrimSpace(step.ID) != step.ID || step.Action == "" || step.ActionVersion == "" || step.ParameterSchemaRef == "" || step.SchemaVersion == "" || step.Capability == "" {
			return nil, errors.New("invalid step")
		}
		if _, exists := index[step.ID]; exists {
			return nil, fmt.Errorf("duplicate step %s", step.ID)
		}
		if err := s.Catalog.ValidateStep(step); err != nil {
			return nil, err
		}
		index[step.ID] = i
		step.DependsOn = append([]string{}, step.DependsOn...)
		sort.Strings(step.DependsOn)
		normalized[i] = step
	}
	for _, step := range normalized {
		for i, dep := range step.DependsOn {
			if _, ok := index[dep]; !ok {
				return nil, fmt.Errorf("unknown dependency %s", dep)
			}
			if i > 0 && dep == step.DependsOn[i-1] {
				return nil, fmt.Errorf("duplicate dependency %s", dep)
			}
		}
	}
	state := map[string]uint8{}
	var visit func(string) error
	visit = func(id string) error {
		if state[id] == 1 {
			return errors.New("cyclic dependency")
		}
		if state[id] == 2 {
			return nil
		}
		state[id] = 1
		for _, dep := range normalized[index[id]].DependsOn {
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}
	for _, step := range normalized {
		if err := visit(step.ID); err != nil {
			return nil, err
		}
	}
	sort.Slice(normalized, func(i, j int) bool { return normalized[i].ID < normalized[j].ID })
	return normalized, nil
}
