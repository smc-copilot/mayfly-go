package application_test

import (
	"context"
	"errors"
	"fmt"
	"mayfly-go/internal/weknora/application"
	"mayfly-go/internal/weknora/domain/integration"
	"testing"
)

type directoryUpstream struct {
	*upstream
	pages int
	mode  string
}

func (u *directoryUpstream) RegisteredUsers(context.Context, string, int, int) (integration.RegisteredPage, error) {
	return integration.RegisteredPage{}, nil
}
func (u *directoryUpstream) Spaces(context.Context, string, string, uint64, int, int) (integration.SpacePage, error) {
	return integration.SpacePage{}, nil
}
func (u *directoryUpstream) Agents(context.Context, string, uint64) (integration.Agents, error) {
	return integration.Agents{}, nil
}
func (u *directoryUpstream) Members(_ context.Context, _ string, tenant uint64, _ string, page, size int) (integration.MemberPage, error) {
	u.pages++
	if tenant != 42 || size != 100 {
		return integration.MemberPage{}, errors.New("wrong tenant")
	}
	if page == 1 {
		members := make([]integration.Member, 100)
		for i := range members {
			members[i] = integration.Member{UserID: fmt.Sprintf("user-%d", i), Role: "member", Status: "active"}
		}
		if u.mode == "short" {
			members = members[:2]
		}
		if u.mode == "duplicate" {
			members[2].UserID = members[3].UserID
		}
		members[0] = integration.Member{UserID: "a", Role: "owner", Status: "active"}
		members[1] = integration.Member{UserID: "b", Role: "owner", Status: "inactive"}
		return integration.MemberPage{Members: members, Total: 101}, nil
	}
	return integration.MemberPage{Members: []integration.Member{{UserID: "c", Role: "owner", Status: "active"}}, Total: 101}, nil
}
func TestOwnersReadAllPagesAndOnlyActiveOwners(t *testing.T) {
	ctx, s, u, _ := setup(t)
	d := &directoryUpstream{upstream: u}
	s.Remote = func(string) (integration.Remote, error) { return d, nil }
	out, err := s.Owners(ctx, 1, 42)
	if err != nil || d.pages != 2 || len(out.Owners) != 2 || out.Owners[0].UserID != "a" || out.Owners[1].UserID != "c" {
		t.Fatalf("owners %#v pages %d err %v", out, d.pages, err)
	}
	if _, err = s.Owners(ctx, 1, 0); !errors.Is(err, application.ErrInvalid) {
		t.Fatalf("invalid tenant %v", err)
	}
}

type deniedHost struct{ host }

func (deniedHost) Check(context.Context, uint64) error { return integration.ErrDenied }
func TestDirectoryDeniedBeforeRemote(t *testing.T) {
	ctx, s, _, _ := setup(t)
	s.Host = deniedHost{}
	calls := 0
	s.Remote = func(string) (integration.Remote, error) { calls++; return nil, errors.New("remote called") }
	_, err := s.RegisteredUsers(ctx, 1, "token", 0, 50)
	if !errors.Is(err, integration.ErrDenied) {
		t.Fatalf("registered users: %v", err)
	}
	_, err = s.Spaces(ctx, 1, "", 0, 1, 20)
	if !errors.Is(err, integration.ErrDenied) {
		t.Fatalf("spaces: %v", err)
	}
	_, err = s.Members(ctx, 1, 42, "", 1, 20)
	if !errors.Is(err, integration.ErrDenied) {
		t.Fatalf("members: %v", err)
	}
	_, err = s.Owners(ctx, 1, 42)
	if !errors.Is(err, integration.ErrDenied) {
		t.Fatalf("owners: %v", err)
	}
	_, err = s.Agents(ctx, 1, 42)
	if !errors.Is(err, integration.ErrDenied) {
		t.Fatalf("agents: %v", err)
	}
	_, err = s.KnowledgeBases(ctx, 1, 42)
	if !errors.Is(err, integration.ErrDenied) {
		t.Fatalf("knowledge bases: %v", err)
	}
	if calls != 0 {
		t.Fatalf("upstream factory called %d times", calls)
	}
}

func TestOwnersRejectIncompleteOrDuplicatePages(t *testing.T) {
	for _, mode := range []string{"short", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			ctx, s, u, _ := setup(t)
			d := &directoryUpstream{upstream: u, mode: mode}
			s.Remote = func(string) (integration.Remote, error) { return d, nil }
			_, err := s.Owners(ctx, 1, 42)
			if integration.Status(err) != "unexpected" {
				t.Fatalf("got %v", err)
			}
		})
	}
}
