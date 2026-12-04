package application

import (
	"context"
	"strings"
	"time"

	"mayfly-go/internal/weknora/domain/integration"
)

func directoryRemote(r integration.Remote) (integration.DirectoryRemote, error) {
	d, ok := r.(integration.DirectoryRemote)
	if !ok {
		return nil, ErrAPIUnsupported
	}
	return d, nil
}

func (s *Service) RegisteredUsers(ctx context.Context, id uint64, token string, offset, limit int) (integration.RegisteredPage, error) {
	if offset < 0 || limit < 1 || limit > 200 || len(token) > 8192 || strings.TrimSpace(token) == "" {
		return integration.RegisteredPage{}, ErrInvalid
	}
	row, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return integration.RegisteredPage{}, err
	}
	if !row.Enabled {
		return integration.RegisteredPage{}, ErrDisabled
	}
	r, err := s.Remote(row.APIURL)
	if err != nil {
		return integration.RegisteredPage{}, err
	}
	d, err := directoryRemote(r)
	if err != nil {
		return integration.RegisteredPage{}, err
	}
	return d.RegisteredUsers(ctx, token, offset, limit)
}

func validPage(page, size int, query string) bool {
	return page > 0 && page <= 1000000 && size > 0 && size <= 100 && len(query) <= 400
}

func (s *Service) Spaces(ctx context.Context, id uint64, keyword string, tenant uint64, page, size int) (integration.SpacePage, error) {
	if !validPage(page, size, keyword) {
		return integration.SpacePage{}, ErrInvalid
	}
	r, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.SpacePage{}, err
	}
	d, err := directoryRemote(r)
	if err != nil {
		return integration.SpacePage{}, err
	}
	return d.Spaces(ctx, key, keyword, tenant, page, size)
}

func (s *Service) Members(ctx context.Context, id, tenant uint64, query string, page, size int) (integration.MemberPage, error) {
	if tenant == 0 || !validPage(page, size, query) {
		return integration.MemberPage{}, ErrInvalid
	}
	r, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.MemberPage{}, err
	}
	d, err := directoryRemote(r)
	if err != nil {
		return integration.MemberPage{}, err
	}
	return d.Members(ctx, key, tenant, query, page, size)
}

func (s *Service) Owners(ctx context.Context, id, tenant uint64) (integration.Owners, error) {
	if tenant == 0 {
		return integration.Owners{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.Owners{}, err
	}
	d, err := directoryRemote(r)
	if err != nil {
		return integration.Owners{}, err
	}
	out := integration.Owners{Owners: []integration.Member{}}
	seen := make(map[string]struct{})
	const size = 100
	var total int64 = -1
	for page := 1; page <= 10000; page++ {
		v, err := d.Members(ctx, key, tenant, "", page, size)
		if err != nil {
			return integration.Owners{}, err
		}
		if total < 0 {
			total = v.Total
		}
		if v.Total != total || v.Total < 0 {
			return integration.Owners{}, integration.StatusError("unexpected")
		}
		remaining := total - int64((page-1)*size)
		expected := int64(size)
		if remaining < expected {
			expected = remaining
		}
		if expected < 0 || int64(len(v.Members)) != expected {
			return integration.Owners{}, integration.StatusError("unexpected")
		}
		for _, m := range v.Members {
			if m.UserID == "" {
				return integration.Owners{}, integration.StatusError("unexpected")
			}
			if _, exists := seen[m.UserID]; exists {
				return integration.Owners{}, integration.StatusError("unexpected")
			}
			seen[m.UserID] = struct{}{}
			if m.Role == "owner" && m.Status == "active" {
				out.Owners = append(out.Owners, m)
			}
		}
		if int64(len(seen)) == total {
			return out, nil
		}
	}
	return integration.Owners{}, integration.StatusError("unexpected")
}

func (s *Service) Agents(ctx context.Context, id, tenant uint64) (integration.Agents, error) {
	if tenant == 0 {
		return integration.Agents{}, ErrInvalid
	}
	r, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.Agents{}, err
	}
	d, err := directoryRemote(r)
	if err != nil {
		return integration.Agents{}, err
	}
	return d.Agents(ctx, key, tenant)
}

func (s *Service) KnowledgeBases(ctx context.Context, id, tenant uint64) (integration.KnowledgeBases, error) {
	if tenant == 0 {
		return integration.KnowledgeBases{}, ErrInvalid
	}
	remote, key, err := s.platformReader(ctx, id)
	if err != nil {
		return integration.KnowledgeBases{}, err
	}
	reader, ok := remote.(integration.KnowledgeBaseRemote)
	if !ok {
		return integration.KnowledgeBases{}, ErrAPIUnsupported
	}
	return reader.KnowledgeBases(ctx, key, tenant)
}
