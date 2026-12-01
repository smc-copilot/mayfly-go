package application

import (
	"context"

	"mayfly-go/internal/weknora/domain/integration"
)

const auditPageSize = 30

func (s *Service) RuntimeQueues(ctx context.Context, id uint64) (integration.RuntimeSnapshot, error) {
	remote, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.RuntimeSnapshot{}, err
	}
	result, err := remote.RuntimeQueues(ctx, key)
	if err != nil {
		return integration.RuntimeSnapshot{}, &integration.PlatformKeyCheckError{Stage: "runtime", Cause: err}
	}
	return result, nil
}

func (s *Service) AuditLog(ctx context.Context, id, afterID uint64) (integration.AuditPage, error) {
	remote, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.AuditPage{}, err
	}
	result, err := remote.AuditLog(ctx, key, afterID, auditPageSize)
	if err != nil {
		return integration.AuditPage{}, &integration.PlatformKeyCheckError{Stage: "audit", Cause: err}
	}
	return result, nil
}

func (s *Service) platformReader(ctx context.Context, id uint64) (integration.Remote, string, error) {
	row, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if !row.Enabled {
		return nil, "", ErrDisabled
	}
	if row.AdminKeyCipher == "" {
		return nil, "", ErrAdminKey
	}
	key, err := s.Secrets.Decrypt(row.AdminKeyCipher)
	if err != nil || key == "" {
		return nil, "", ErrAdminKey
	}
	remote, err := s.Remote(row.APIURL)
	return remote, key, err
}
