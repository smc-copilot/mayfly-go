package application

import (
	"context"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mayfly-go/internal/pkg/consts"
	"mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/domain/repository"
)

var ErrPolicy = errors.New("WeKnora must explicitly use create_personal")
var ErrOIDC = errors.New("WeKnora OIDC does not match the selected Casdoor application")

const (
	ready           = "ready"
	running         = "running"
	complete        = "complete"
	conflict        = "conflict"
	unknown         = "unknown"
	pending         = "workspace_pending"
	failed          = "failed"
	expired         = "session_expired"
	existing        = "existing_review"
	planLifetime    = 10 * time.Minute
	operationBudget = 60 * time.Second
	leaseRecovery   = 3 * time.Minute
)

func (s *Service) Users(ctx context.Context, id uint64, keyword string, page, size int) (Page[integration.DirectoryUser], error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return Page[integration.DirectoryUser]{}, err
	}
	if !inst.Enabled {
		return Page[integration.DirectoryUser]{}, ErrDisabled
	}
	if len(keyword) > 128 {
		return Page[integration.DirectoryUser]{}, ErrInvalid
	}
	if inst.CasdoorApplicationID == 0 {
		return Page[integration.DirectoryUser]{}, ErrSource
	}
	if err := s.Directory.Scope(ctx, inst.CasdoorServiceID, inst.CasdoorOrganizationID); err != nil {
		return Page[integration.DirectoryUser]{}, ErrSource
	}
	page, size = pageBounds(page, size)
	list, total, err := s.Directory.Users(ctx, inst.CasdoorServiceID, inst.CasdoorOrganizationID, strings.TrimSpace(keyword), page, size)
	if err != nil {
		return Page[integration.DirectoryUser]{}, ErrSource
	}
	return Page[integration.DirectoryUser]{List: list, Total: total}, nil
}

func (s *Service) Operations(ctx context.Context, id uint64, page, size int) (Page[entity.Operation], error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return Page[entity.Operation]{}, err
	}
	if inst.CasdoorApplicationID == 0 {
		return Page[entity.Operation]{List: []entity.Operation{}}, nil
	}
	operator, err := actor(ctx)
	if err != nil {
		return Page[entity.Operation]{}, err
	}
	if err := s.Directory.Scope(ctx, inst.CasdoorServiceID, inst.CasdoorOrganizationID); err != nil {
		return Page[entity.Operation]{}, ErrSource
	}
	page, size = pageBounds(page, size)
	list, total, err := s.Store.Operations(ctx, id, (page-1)*size, size)
	for i := range list {
		setOperationAction(&list[i], inst, operator)
	}
	return Page[entity.Operation]{List: list, Total: total}, err
}

func (s *Service) source(ctx context.Context, inst *entity.Instance, id uint64) (integration.SourceUser, error) {
	if inst.CasdoorApplicationID == 0 || id == 0 {
		return integration.SourceUser{}, ErrSource
	}
	source, err := s.Directory.Resolve(ctx, inst.CasdoorServiceID, inst.CasdoorOrganizationID, inst.CasdoorApplicationID, id)
	if err != nil {
		return integration.SourceUser{}, ErrSource
	}
	address, err := mail.ParseAddress(source.Email)
	if err != nil || address.Address != source.Email || len(source.Email) > 255 || source.SourceID == "" || len(source.SourceID) > 128 || source.ObjectID == "" || len(source.ObjectID) > 255 {
		return integration.SourceUser{}, ErrSource
	}
	return source, nil
}

func validateUsername(name string) bool {
	n := utf8.RuneCountInString(name)
	if n < 2 || n > 50 || !utf8.ValidString(name) {
		return false
	}
	return strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) }) < 0
}

func strictOrigin(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		host = strings.TrimSuffix(host, ":"+u.Port())
	}
	return u.Scheme + "://" + host
}

func proofOIDC(ctx context.Context, c integration.Remote, source integration.SourceUser) error {
	target, err := c.OIDCAuthorization(ctx)
	origin := strictOrigin(source.ProviderURL)
	if err != nil || origin == "" || source.ClientID == "" || source.ClientID != target.ClientID || origin != strictOrigin(target.URL) {
		return ErrOIDC
	}
	parsed, err := url.Parse(target.URL)
	if err != nil || parsed.EscapedPath() != "/login/oauth/authorize" {
		return ErrOIDC
	}
	return nil
}

func authorizeUpstream(ctx context.Context, c integration.Remote, token string) error {
	if !validCredential(token) {
		return ErrSession
	}
	if err := c.Admin(ctx, token); err != nil {
		if status := integration.Status(err); status == "auth_failed" || status == "forbidden" {
			return ErrSession
		}
		return err
	}
	return nil
}

func personalPolicy(ctx context.Context, c integration.Remote, token string) error {
	mode, err := c.Settings(ctx, token, true)
	if err != nil {
		if integration.Status(err) == "unsupported" {
			return ErrPolicy
		}
		return err
	}
	if mode != "create_personal" {
		return ErrPolicy
	}
	return nil
}

func (s *Service) checkAdminKey(ctx context.Context, inst *entity.Instance, c integration.Remote) error {
	key, err := s.Secrets.Decrypt(inst.AdminKeyCipher)
	if err != nil {
		return ErrAdminKey
	}
	if err := c.ValidatePlatformKey(ctx, key); err != nil {
		return ErrAdminKey
	}
	return nil
}

func exactUser(users []integration.User, username, email string) (integration.User, bool) {
	if len(users) != 1 {
		return integration.User{}, false
	}
	user := users[0]
	return user, user.Active && user.ID != "" && user.Username == username && user.Email == email
}

func (s *Service) Prepare(ctx context.Context, id, userID uint64, username, token string) (*entity.Operation, error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if !inst.Enabled {
		return nil, ErrDisabled
	}
	operator, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, operationBudget)
	defer cancel()
	source, err := s.source(ctx, inst, userID)
	if err != nil {
		return nil, err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		username = source.Username
	}
	if !validateUsername(username) {
		return nil, ErrInvalid
	}
	c, err := s.Remote(inst.APIURL)
	if err != nil {
		return nil, ErrInvalid
	}
	if err := authorizeUpstream(ctx, c, token); err != nil {
		return nil, err
	}
	if err := proofOIDC(ctx, c, source); err != nil {
		return nil, err
	}
	if err := personalPolicy(ctx, c, token); err != nil {
		return nil, err
	}
	if err := s.checkAdminKey(ctx, inst, c); err != nil {
		return nil, err
	}
	previous, err := s.Store.UnresolvedOperation(ctx, inst, source.SourceID)
	if err == nil {
		if previous.ActorID != operator {
			return nil, ErrOperation
		}
		setOperationAction(previous, inst, operator)
		return previous, nil
	}
	if !errors.Is(err, repository.ErrMissing) {
		return nil, err
	}
	users, err := c.FindUsers(ctx, token, username, source.Email)
	if err != nil {
		return nil, err
	}
	op := &entity.Operation{InstanceID: id, InstanceRevision: inst.Revision, ActorID: operator, UserID: userID, SourceID: source.SourceID, SourceObjectID: source.ObjectID, Username: username, Email: source.Email, State: ready}
	binding, err := s.Store.Binding(ctx, inst, op.SourceID)
	if err != nil && !errors.Is(err, repository.ErrMissing) {
		return nil, err
	}
	user, exact := exactUser(users, username, source.Email)
	switch {
	case binding != nil && (!exact || !matchesBinding(binding, op, user)):
		op.State, op.Reason = conflict, "identity_conflict"
	case binding != nil:
		s.checkWorkspace(ctx, inst, c, op, user)
	case len(users) > 0 && exact:
		op.State, op.Reason = existing, "existing_account"
	case len(users) > 0:
		op.State, op.Reason = conflict, "identity_conflict"
	}
	if err := s.Store.AddOperation(ctx, op); err != nil {
		return nil, err
	}
	setOperationAction(op, inst, operator)
	return op, nil
}

func setOperationAction(op *entity.Operation, inst *entity.Instance, operator uint64) {
	if !inst.Enabled || (inst.ActiveOperationID != 0 && inst.ActiveOperationID != op.ID) {
		return
	}
	if op.ActorID != operator && operator != consts.AdminId {
		return
	}
	switch op.State {
	case complete, failed, conflict:
	case ready:
		op.CanAct = op.ActorID == operator && op.InstanceRevision == inst.Revision && time.Since(op.CreatedAt) <= planLifetime
	case running:
		op.CanAct = time.Since(op.UpdatedAt) >= leaseRecovery
	case pending, unknown:
		op.CanAct = true
	case existing:
		op.CanAct = op.Attempted || op.TargetUserID != ""
	case expired:
		op.CanAct = op.Attempted || (op.ActorID == operator && op.InstanceRevision == inst.Revision && time.Since(op.CreatedAt) <= planLifetime)
	}
}

func matchesBinding(binding *entity.UserBinding, op *entity.Operation, user integration.User) bool {
	return binding.SourceID == op.SourceID && binding.SourceObjectID == op.SourceObjectID && binding.TargetUserID == user.ID &&
		binding.Email == op.Email && binding.Username == op.Username && binding.TenantID == user.TenantID
}

func (s *Service) checkWorkspace(ctx context.Context, inst *entity.Instance, c integration.Remote, op *entity.Operation, user integration.User) {
	op.TargetUserID, op.PersonalTenantID = user.ID, user.TenantID
	op.State, op.Reason = pending, "workspace_unverified"
	key, err := s.Secrets.Decrypt(inst.AdminKeyCipher)
	if err != nil || user.TenantID == 0 {
		return
	}
	if err := c.Tenant(ctx, key, user.TenantID); err != nil {
		return
	}
	op.State, op.Reason = complete, ""
}

func (s *Service) RunOperation(ctx context.Context, id, opID uint64, token string, reconcile bool) (*entity.Operation, error) {
	inst, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if !inst.Enabled {
		return nil, ErrDisabled
	}
	operator, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Directory.Scope(ctx, inst.CasdoorServiceID, inst.CasdoorOrganizationID); err != nil {
		return nil, ErrSource
	}
	op, err := s.Store.Operation(ctx, id, opID)
	if err != nil {
		return nil, err
	}
	if op.ActorID != operator && (!reconcile || op.State == complete || operator != consts.AdminId) {
		return nil, ErrDenied
	}
	if op.State == complete {
		return op, nil
	}
	now := time.Now().UTC()
	switch {
	case reconcile:
		switch op.State {
		case running:
			if now.Sub(op.UpdatedAt) < leaseRecovery {
				return nil, repository.ErrChanged
			}
		case unknown, pending:
		case existing:
			if !op.Attempted && op.TargetUserID == "" {
				return nil, ErrOperation
			}
		case expired:
			if !op.Attempted {
				return nil, ErrOperation
			}
		default:
			return nil, ErrOperation
		}
	case op.State == ready || (op.State == expired && !op.Attempted):
		if op.InstanceRevision != inst.Revision || now.Sub(op.CreatedAt) > planLifetime {
			return nil, ErrOperation
		}
	default:
		return nil, ErrOperation
	}
	if !validCredential(token) {
		return nil, ErrSession
	}
	if err := s.Store.ClaimOperation(ctx, inst, op, now); err != nil {
		return nil, err
	}
	claimed, err := s.Store.Operation(ctx, id, opID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, operationBudget)
	defer cancel()
	var binding *entity.UserBinding
	if reconcile {
		binding, err = s.lookupOperation(ctx, inst, claimed, token, false)
	} else {
		binding, err = s.lookupOperation(ctx, inst, claimed, token, true)
	}
	if err != nil {
		claimed.State, claimed.Reason = failed, "upstream_failure"
		if reconcile || claimed.Attempted {
			claimed.State, claimed.Reason = unknown, "create_uncertain"
		}
		if errors.Is(err, ErrSession) || integration.Status(err) == "auth_failed" {
			claimed.State, claimed.Reason = expired, "session_required"
		} else if errors.Is(err, ErrPolicy) {
			claimed.Reason = "policy_mismatch"
		} else if errors.Is(err, ErrOIDC) {
			claimed.Reason = "identity_unverified"
		} else if errors.Is(err, ErrSource) {
			claimed.Reason = "source_changed"
		}
	}
	commitCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err := s.Store.FinishOperation(commitCtx, claimed, binding); err != nil {
		return nil, err
	}
	result, err := s.Store.Operation(commitCtx, id, opID)
	if err != nil {
		return nil, err
	}
	inst.ActiveOperationID = 0
	setOperationAction(result, inst, operator)
	return result, nil
}

func (s *Service) lookupOperation(ctx context.Context, inst *entity.Instance, op *entity.Operation, token string, create bool) (*entity.UserBinding, error) {
	c, err := s.Remote(inst.APIURL)
	if err != nil {
		return nil, err
	}
	if err := authorizeUpstream(ctx, c, token); err != nil {
		return nil, err
	}
	source, err := s.source(ctx, inst, op.UserID)
	if err != nil || source.SourceID != op.SourceID || source.ObjectID != op.SourceObjectID || source.Email != op.Email {
		return nil, ErrSource
	}
	if err := proofOIDC(ctx, c, source); err != nil {
		return nil, err
	}
	users, err := c.FindUsers(ctx, token, op.Username, op.Email)
	if err != nil {
		return nil, err
	}
	user, exact := exactUser(users, op.Username, op.Email)
	existingBinding, err := s.Store.Binding(ctx, inst, op.SourceID)
	if err != nil && !errors.Is(err, repository.ErrMissing) {
		return nil, err
	}
	switch {
	case existingBinding != nil && (!exact || !matchesBinding(existingBinding, op, user)):
		op.State, op.Reason = conflict, "identity_conflict"
		return nil, nil
	case existingBinding != nil:
		s.checkWorkspace(ctx, inst, c, op, user)
		return nil, nil
	case len(users) > 0:
		if exact && op.TargetUserID == user.ID && op.PersonalTenantID == user.TenantID {
			s.checkWorkspace(ctx, inst, c, op, user)
			return s.binding(inst, op, user), nil
		}
		op.State, op.Reason = conflict, "identity_conflict"
		if exact {
			op.State, op.Reason = existing, "existing_account"
		}
		return nil, nil
	case !create:
		op.State, op.Reason = failed, "no_account"
		return nil, nil
	}
	if _, err := s.Store.UnresolvedOperation(ctx, inst, op.SourceID); err == nil {
		op.State, op.Reason = unknown, "create_uncertain"
		return nil, nil
	} else if !errors.Is(err, repository.ErrMissing) {
		return nil, err
	}
	if err := personalPolicy(ctx, c, token); err != nil {
		return nil, err
	}
	if err := s.checkAdminKey(ctx, inst, c); err != nil {
		return nil, err
	}
	if err := s.Store.MarkAttempt(ctx, op); err != nil {
		return nil, err
	}
	op.Attempted = true
	user, created, err := c.CreateUser(ctx, token, op.Username, op.Email)
	if err != nil {
		if integration.Status(err) == "conflict" {
			op.State, op.Reason = conflict, "identity_conflict"
			return nil, nil
		}
		return nil, err
	}
	if !created {
		op.State, op.Reason = existing, "existing_account"
		return nil, nil
	}
	if exactUser, exact := exactUser([]integration.User{user}, op.Username, op.Email); !exact || exactUser.TenantID == 0 {
		op.State, op.Reason = unknown, "identity_unverified"
		return nil, nil
	}
	op.TargetUserID, op.PersonalTenantID = user.ID, user.TenantID
	op.State, op.Reason = pending, "workspace_unverified"
	readback, err := c.FindUsers(ctx, token, op.Username, op.Email)
	if err != nil {
		return nil, nil
	}
	verified, exact := exactUser(readback, op.Username, op.Email)
	if !exact || verified.ID != user.ID || verified.TenantID != user.TenantID {
		return nil, nil
	}
	s.checkWorkspace(ctx, inst, c, op, verified)
	return s.binding(inst, op, verified), nil
}

func (s *Service) binding(inst *entity.Instance, op *entity.Operation, user integration.User) *entity.UserBinding {
	return &entity.UserBinding{InstanceID: inst.ID, ServiceID: inst.CasdoorServiceID, OrganizationID: inst.CasdoorOrganizationID, SourceID: op.SourceID, SourceObjectID: op.SourceObjectID, TargetUserID: user.ID, TenantID: user.TenantID, Username: op.Username, Email: op.Email}
}
