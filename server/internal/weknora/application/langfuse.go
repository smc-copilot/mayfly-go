package application

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/domain/repository"
)

type LangfuseInput struct {
	Host        string  `json:"host"`
	PublicKey   *string `json:"publicKey"`
	SecretKey   *string `json:"secretKey"`
	ProjectID   string  `json:"projectId"`
	Environment string  `json:"environment"`
	Release     string  `json:"release"`
	Enabled     bool    `json:"enabled"`
}

type LangfuseView struct {
	entity.Langfuse
	PublicKeyConfigured bool          `json:"publicKeyConfigured"`
	SecretKeyConfigured bool          `json:"secretKeyConfigured"`
	Check               *entity.Check `json:"check,omitempty"`
}

func (s *Service) SaveLangfuse(ctx context.Context, id uint64, in LangfuseInput) (*InstanceView, error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(in.ProjectID) > 128 || len(in.Environment) > 64 || len(in.Release) > 128 {
		return nil, ErrInvalid
	}
	old, err := s.Store.Langfuse(ctx, id)
	if err != nil && !errors.Is(err, repository.ErrMissing) {
		return nil, err
	}
	var previous uint64
	row := entity.Langfuse{InstanceID: id, ProjectID: strings.TrimSpace(in.ProjectID), Environment: strings.TrimSpace(in.Environment), Release: strings.TrimSpace(in.Release), Enabled: in.Enabled, Revision: 1}
	if in.Host != "" || in.Enabled {
		row.Host, err = address(in.Host)
		if err != nil {
			return nil, err
		}
		if _, err := s.Remote(row.Host); err != nil {
			return nil, ErrInvalid
		}
	}
	if old != nil {
		previous = old.Revision
		row.Revision = previous + 1
		if old.Host == row.Host {
			row.PublicKeyCipher = old.PublicKeyCipher
			row.SecretKeyCipher = old.SecretKeyCipher
		} else if in.Enabled && (in.PublicKey == nil || in.SecretKey == nil) {
			return nil, ErrKeyChange
		}
	}
	if row.Enabled && row.ProjectID == "" {
		return nil, ErrInvalid
	}
	row.PublicKeyCipher, err = s.secret(in.PublicKey, row.PublicKeyCipher, row.Enabled)
	if err != nil {
		return nil, err
	}
	row.SecretKeyCipher, err = s.secret(in.SecretKey, row.SecretKeyCipher, row.Enabled)
	if err != nil {
		return nil, err
	}
	if err := s.Store.SaveLangfuse(ctx, inst, &row, previous); err != nil {
		return nil, err
	}
	return s.view(ctx, inst, true)
}

func (s *Service) TestLangfuse(ctx context.Context, id uint64) (*InstanceView, error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	row, err := s.Store.Langfuse(ctx, id)
	if err != nil {
		return nil, err
	}
	if !inst.Enabled || !row.Enabled {
		return nil, ErrDisabled
	}
	check := newCheck(id, row.Revision, "langfuse", "ok")
	c, err := s.Remote(row.Host)
	if err != nil {
		return nil, ErrInvalid
	}
	pub, err := s.Secrets.Decrypt(row.PublicKeyCipher)
	if err != nil {
		return nil, err
	}
	sec, err := s.Secrets.Decrypt(row.SecretKeyCipher)
	if err != nil {
		return nil, err
	}
	p, err := c.Project(ctx, pub, sec, row.ProjectID)
	check.Status = integration.Status(err)
	if err == nil {
		check.Details = entity.CheckDetails{ProjectID: p.ID, ProjectName: p.Name}
	}
	if err := s.Store.SaveChecks(ctx, inst, row.Revision, []entity.Check{check}); err != nil {
		return nil, err
	}
	return s.view(ctx, inst, true)
}

var evidenceID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)

func (s *Service) Evidence(ctx context.Context, id uint64, kind, evidence string) (*InstanceView, error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	operator, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.Store.Langfuse(ctx, id)
	if err != nil {
		return nil, err
	}
	if !inst.Enabled || !row.Enabled {
		return nil, ErrDisabled
	}
	checks, err := s.Store.Checks(ctx, id)
	if err != nil {
		return nil, err
	}
	valid := false
	for _, check := range checks {
		if check.Kind == "langfuse" && check.Revision == row.Revision && check.Status == "ok" && check.Details.ProjectID == row.ProjectID {
			valid = true
		}
	}
	if !valid {
		return nil, ErrEvidence
	}
	now := time.Now().UTC()
	switch kind {
	case "deployment":
		row.AppliedAt = &now
		row.AppliedBy = operator
		row.TrackingAt = nil
		row.TrackingBy = 0
		row.TrackingEvidence = ""
	case "trace":
		if row.AppliedAt == nil || row.EvidenceInstanceRevision != inst.Revision || !evidenceID.MatchString(evidence) {
			return nil, ErrEvidence
		}
		row.TrackingAt = &now
		row.TrackingBy = operator
		row.TrackingEvidence = evidence
	default:
		return nil, ErrInvalid
	}
	row.EvidenceInstanceRevision = inst.Revision
	if err := s.Store.SaveLangfuseEvidence(ctx, inst, row); err != nil {
		return nil, err
	}
	return s.view(ctx, inst, true)
}
