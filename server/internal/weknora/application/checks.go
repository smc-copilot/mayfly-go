package application

import (
	"context"
	"errors"
	"sync"
	"time"

	"mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/domain/repository"
	"mayfly-go/pkg/gox"
	"mayfly-go/pkg/logx"
)

func (s *Service) Refresh(ctx context.Context, id uint64, includeLangfuse bool) (*InstanceView, error) {
	row, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if !row.Enabled {
		return nil, ErrDisabled
	}
	if err := s.checkInstance(ctx, row); err != nil {
		return nil, err
	}
	return s.view(ctx, row, includeLangfuse)
}

func newCheck(id, revision uint64, kind, status string) entity.Check {
	return entity.Check{InstanceID: id, Kind: kind, Revision: revision, Status: status, CheckedAt: time.Now().UTC()}
}

func (s *Service) checkInstance(ctx context.Context, row *entity.Instance) error {
	started := time.Now().UTC()
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	checks := make([]entity.Check, 0, 6)
	add := func(kind, status string, details entity.CheckDetails) {
		check := newCheck(row.ID, row.Revision, kind, status)
		check.CheckedAt = started
		check.Details = details
		checks = append(checks, check)
	}
	remote, err := s.Remote(row.APIURL)
	if err != nil {
		for _, kind := range []string{"health", "oidc", "queues", "capabilities", "info", "parser"} {
			add(kind, integration.Status(err), entity.CheckDetails{})
		}
		return s.persistChecks(ctx, row, checks)
	}
	add("health", integration.Status(remote.Health(ctx)), entity.CheckDetails{})
	oidc, err := remote.OIDCEnabled(ctx)
	status := integration.Status(err)
	if err == nil && !oidc {
		status = "disabled"
	}
	add("oidc", status, entity.CheckDetails{})
	if row.AdminKeyCipher == "" {
		add("queues", "unconfigured", entity.CheckDetails{})
	} else {
		key, err := s.Secrets.Decrypt(row.AdminKeyCipher)
		if err != nil {
			add("queues", "failed", entity.CheckDetails{})
		} else {
			queues, err := remote.Queues(ctx, key)
			status := integration.Status(err)
			details := entity.CheckDetails{}
			if err == nil {
				details.Available = &queues.Available
				if queues.Available {
					details.Queues = &queues.Queues
				} else {
					status = "unavailable"
				}
			}
			add("queues", status, details)
		}
	}
	if row.RuntimeKeyCipher == "" {
		for _, kind := range []string{"capabilities", "info", "parser"} {
			add(kind, "unconfigured", entity.CheckDetails{})
		}
	} else {
		key, err := s.Secrets.Decrypt(row.RuntimeKeyCipher)
		if err != nil {
			for _, kind := range []string{"capabilities", "info", "parser"} {
				add(kind, "failed", entity.CheckDetails{})
			}
		} else {
			add("capabilities", integration.Status(remote.Capabilities(ctx, key)), entity.CheckDetails{})
			info, err := remote.Info(ctx, key, row.RuntimeTenantID)
			add("info", integration.Status(err), entity.CheckDetails{Version: info.Version, Edition: info.Edition, UptimeSeconds: info.UptimeSeconds})
			connected, err := remote.Parser(ctx, key, row.RuntimeTenantID)
			details := entity.CheckDetails{}
			status := integration.Status(err)
			if err == nil {
				details.Connected = &connected
				if !connected {
					status = "unavailable"
				}
			}
			add("parser", status, details)
		}
	}
	return s.persistChecks(ctx, row, checks)
}

func (s *Service) persistChecks(ctx context.Context, row *entity.Instance, checks []entity.Check) error {
	// Persist attempts whose probe budget expired, fenced against a config edit.
	writeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	return s.Store.SaveChecks(writeCtx, row, 0, checks)
}

func (s *Service) CollectDue(ctx context.Context) error {
	rows, err := s.Store.Instances(ctx, "", true)
	if err != nil {
		return err
	}
	jobs := make(chan entity.Instance)
	var workers sync.WaitGroup
	for range min(len(rows), 3) {
		workers.Add(1)
		gox.Go(func() {
			defer workers.Done()
			for row := range jobs {
				if err := s.checkInstance(ctx, &row); err != nil && !errors.Is(err, repository.ErrChanged) {
					logx.ErrorTrace("weknora instance check", err)
				}
			}
		})
	}
	defer workers.Wait()
	defer close(jobs)
	for _, row := range rows {
		select {
		case jobs <- row:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
