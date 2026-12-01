package application

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"strings"
	"time"

	"mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/domain/repository"
	"mayfly-go/pkg/contextx"
)

var (
	ErrDenied         = integration.ErrDenied
	ErrInvalid        = errors.New("invalid weknora configuration")
	ErrAdminKey       = errors.New("weknora platform API key verification failed")
	ErrDuplicate      = repository.ErrDuplicate
	ErrNetworkPolicy  = errors.New("weknora endpoint not allowed by network policy")
	ErrAPIUnsupported = errors.New("weknora management endpoint is not available")
	ErrSource         = errors.New("casdoor source could not be verified")
	ErrDisabled       = errors.New("weknora instance is disabled")
	ErrOperation      = errors.New("weknora operation cannot proceed")
	ErrSession        = errors.New("weknora administrator session required")
	ErrKeyChange      = errors.New("new credentials are required when the endpoint changes")
	ErrEvidence       = errors.New("weknora deployment evidence is incomplete")
)

type Service struct {
	Store     repository.Store
	Host      integration.HostAccess
	Secrets   integration.Secrets
	Directory integration.Directory
	Remote    func(string) (integration.Remote, error)
}

type InstanceInput struct {
	ID                    uint64  `json:"id,string"`
	Environment           string  `json:"environment"`
	APIURL                string  `json:"apiUrl"`
	WebURL                string  `json:"webUrl"`
	Deployment            string  `json:"deployment"`
	MachineID             uint64  `json:"machineId,string"`
	CasdoorServiceID      uint64  `json:"casdoorServiceId,string"`
	CasdoorOrganizationID uint64  `json:"casdoorOrganizationId,string"`
	CasdoorApplicationID  uint64  `json:"casdoorApplicationId,string"`
	RuntimeTenantID       uint64  `json:"runtimeTenantId,string"`
	AdminAPIKey           *string `json:"adminApiKey"`
	RuntimeAPIKey         *string `json:"runtimeApiKey"`
	Enabled               bool    `json:"enabled"`
}

type InstanceView struct {
	entity.Instance
	AdminAPIKeyConfigured   bool           `json:"adminApiKeyConfigured"`
	RuntimeAPIKeyConfigured bool           `json:"runtimeApiKeyConfigured"`
	Checks                  []entity.Check `json:"checks"`
	Langfuse                *LangfuseView  `json:"langfuse,omitempty"`
}

type Page[T any] struct {
	List  []T   `json:"list"`
	Total int64 `json:"total"`
}

func pageBounds(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		page = 10000
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

func pageSlice[T any](rows []T, page, size int) Page[T] {
	start := min((page-1)*size, len(rows))
	end := min(start+size, len(rows))
	return Page[T]{List: rows[start:end], Total: int64(len(rows))}
}

func actor(ctx context.Context) (uint64, error) {
	account := contextx.GetLoginAccount(ctx)
	if account == nil || account.Id == 0 {
		return 0, ErrDenied
	}
	return account.Id, nil
}

func (s *Service) authorizedInstance(ctx context.Context, id uint64) (*entity.Instance, error) {
	if _, err := actor(ctx); err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, ErrInvalid
	}
	row, err := s.Store.Instance(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.Host.Check(ctx, row.MachineID); err != nil {
		return nil, err
	}
	return row, nil
}

func (s *Service) List(ctx context.Context, keyword string, page, size int) (Page[InstanceView], error) {
	if _, err := actor(ctx); err != nil {
		return Page[InstanceView]{}, err
	}
	page, size = pageBounds(page, size)
	if len(keyword) > 128 {
		return Page[InstanceView]{}, ErrInvalid
	}
	rows, err := s.Store.Instances(ctx, strings.TrimSpace(keyword), false)
	if err != nil {
		return Page[InstanceView]{}, err
	}
	views := make([]InstanceView, 0, len(rows))
	access := make(map[uint64]bool)
	for _, row := range rows {
		allowed, checked := access[row.MachineID]
		if !checked {
			err := s.Host.Check(ctx, row.MachineID)
			if err != nil && !errors.Is(err, ErrDenied) {
				return Page[InstanceView]{}, err
			}
			allowed = err == nil
			access[row.MachineID] = allowed
		}
		if allowed {
			views = append(views, basicView(row))
		}
	}
	result := pageSlice(views, page, size)
	for i := range result.List {
		row := &result.List[i]
		checks, err := s.Store.Checks(ctx, row.ID)
		if err != nil {
			return Page[InstanceView]{}, err
		}
		for _, check := range checks {
			if check.Kind == "health" && check.Revision == row.Revision {
				row.Checks = append(row.Checks, visibleCheck(row.Instance, check))
				break
			}
		}
	}
	return result, nil
}

func basicView(row entity.Instance) InstanceView {
	return InstanceView{Instance: row, AdminAPIKeyConfigured: row.AdminKeyCipher != "", RuntimeAPIKeyConfigured: row.RuntimeKeyCipher != "", Checks: []entity.Check{}}
}

func (s *Service) Detail(ctx context.Context, id uint64, includeLangfuse bool) (*InstanceView, error) {
	row, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, row, includeLangfuse)
}

func (s *Service) view(ctx context.Context, row *entity.Instance, includeLangfuse bool) (*InstanceView, error) {
	view := basicView(*row)
	checks, err := s.Store.Checks(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	for _, check := range checks {
		if check.Kind == "langfuse" || check.Revision != row.Revision {
			continue
		}
		view.Checks = append(view.Checks, visibleCheck(*row, check))
	}
	if !includeLangfuse {
		return &view, nil
	}
	lf, err := s.Store.Langfuse(ctx, row.ID)
	if errors.Is(err, repository.ErrMissing) {
		return &view, nil
	}
	if err != nil {
		return nil, err
	}
	view.Langfuse = &LangfuseView{Langfuse: *lf, PublicKeyConfigured: lf.PublicKeyCipher != "", SecretKeyConfigured: lf.SecretKeyCipher != ""}
	if lf.EvidenceInstanceRevision != row.Revision {
		view.Langfuse.AppliedAt = nil
		view.Langfuse.AppliedBy = 0
		view.Langfuse.TrackingAt = nil
		view.Langfuse.TrackingBy = 0
		view.Langfuse.TrackingEvidence = ""
	}
	for _, check := range checks {
		if check.Kind != "langfuse" || check.Revision != lf.Revision {
			continue
		}
		view.Langfuse.Check = &check
	}
	return &view, nil
}

func visibleCheck(inst entity.Instance, check entity.Check) entity.Check {
	if !inst.Enabled {
		check.Status = "disabled"
	} else if time.Since(check.CheckedAt) > 5*time.Minute {
		check.Status = "stale"
	}
	return check
}

func (s *Service) Hosts(ctx context.Context, keyword string, page, size int) (Page[integration.HostOption], error) {
	if _, err := actor(ctx); err != nil {
		return Page[integration.HostOption]{}, err
	}
	if len(keyword) > 128 {
		return Page[integration.HostOption]{}, ErrInvalid
	}
	page, size = pageBounds(page, size)
	list, total, err := s.Host.List(ctx, strings.TrimSpace(keyword), page, size)
	return Page[integration.HostOption]{List: list, Total: total}, err
}

func address(value string) (string, error) {
	value = strings.TrimSpace(value)
	u, err := url.Parse(value)
	if err != nil || len(value) > 512 || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ErrInvalid
	}
	return strings.TrimRight(value, "/"), nil
}

func (s *Service) inputRow(ctx context.Context, in InstanceInput) (*entity.Instance, error) {
	api, err := entity.ManagementEndpoint(in.APIURL)
	if err != nil {
		return nil, ErrInvalid
	}
	if in.WebURL == "" {
		in.WebURL = api
	}
	web, err := address(in.WebURL)
	if err != nil {
		return nil, err
	}
	if len([]rune(in.Environment)) > 64 || in.MachineID == 0 {
		return nil, ErrInvalid
	}
	switch in.Deployment {
	case "compose", "helm", "lite", "other":
	default:
		return nil, ErrInvalid
	}
	host, err := s.Host.Describe(ctx, in.MachineID)
	if err != nil {
		return nil, err
	}
	if in.CasdoorServiceID != 0 || in.CasdoorOrganizationID != 0 || in.CasdoorApplicationID != 0 {
		if in.CasdoorServiceID == 0 || in.CasdoorOrganizationID == 0 || in.CasdoorApplicationID == 0 {
			return nil, ErrInvalid
		}
		if err := s.Directory.Application(ctx, in.CasdoorServiceID, in.CasdoorOrganizationID, in.CasdoorApplicationID); err != nil {
			return nil, ErrSource
		}
	}
	name := strings.TrimSpace(host.Name)
	if name == "" {
		name = host.IP
	}
	key := entity.InstanceEndpointKey(in.MachineID, api)
	return &entity.Instance{ID: in.ID, Name: name, Environment: strings.TrimSpace(in.Environment), APIURL: api, EndpointKey: &key, WebURL: web, Deployment: in.Deployment, MachineID: in.MachineID, CasdoorServiceID: in.CasdoorServiceID, CasdoorOrganizationID: in.CasdoorOrganizationID, CasdoorApplicationID: in.CasdoorApplicationID, RuntimeTenantID: in.RuntimeTenantID, Enabled: in.Enabled, Revision: 1}, nil
}

func validCredential(v string) bool {
	if len(v) == 0 || len(v) > 8192 {
		return false
	}
	for _, c := range v {
		if c < 33 || c > 126 {
			return false
		}
	}
	return true
}

func (s *Service) secret(value *string, current string, required bool) (string, error) {
	if value == nil {
		if required && current == "" {
			return "", ErrInvalid
		}
		return current, nil
	}
	v := strings.TrimSpace(*value)
	if v == "" && !required {
		return "", nil
	}
	if !validCredential(v) {
		return "", ErrInvalid
	}
	return s.Secrets.Encrypt(v)
}

func (s *Service) Save(ctx context.Context, in InstanceInput, includeLangfuse bool) (*InstanceView, error) {
	if _, err := actor(ctx); err != nil {
		return nil, err
	}
	var old *entity.Instance
	var previous uint64
	if in.ID != 0 {
		var err error
		old, err = s.authorizedInstance(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if old.ActiveOperationID != 0 {
			return nil, repository.ErrChanged
		}
		previous = old.Revision
	}
	row, err := s.inputRow(ctx, in)
	if err != nil {
		return nil, err
	}
	if err := s.Store.CheckInstanceEndpoint(ctx, *row.EndpointKey, row.ID); err != nil {
		return nil, err
	}
	sameEndpoint := old != nil && row.APIURL == old.APIURL
	if old != nil {
		row.Code = old.Code
		row.Revision = previous + 1
		row.CreatedAt = old.CreatedAt
		if sameEndpoint {
			row.AdminKeyCipher = old.AdminKeyCipher
			if row.RuntimeTenantID == old.RuntimeTenantID {
				row.RuntimeKeyCipher = old.RuntimeKeyCipher
			}
		} else if in.AdminAPIKey == nil {
			return nil, ErrKeyChange
		}
		// The registration identifies one deployment. An endpoint edit or Casdoor
		// rebinding cannot carry existing account mappings to another deployment.
		if (!sameEndpoint || old.MachineID != row.MachineID || old.CasdoorServiceID != row.CasdoorServiceID || old.CasdoorOrganizationID != row.CasdoorOrganizationID || old.CasdoorApplicationID != row.CasdoorApplicationID) && old.CasdoorApplicationID != 0 {
			_, total, err := s.Store.Operations(ctx, old.ID, 0, 1)
			if err != nil {
				return nil, err
			}
			if total > 0 {
				return nil, ErrOperation
			}
		}
	} else {
		row.Code = "wk-" + rand.Text()
	}
	row.AdminKeyCipher, err = s.secret(in.AdminAPIKey, row.AdminKeyCipher, true)
	if err != nil {
		return nil, err
	}
	row.RuntimeKeyCipher, err = s.secret(in.RuntimeAPIKey, row.RuntimeKeyCipher, false)
	if err != nil {
		return nil, err
	}
	if row.RuntimeKeyCipher != "" && row.RuntimeTenantID == 0 {
		return nil, ErrInvalid
	}
	if old == nil || in.AdminAPIKey != nil || !sameEndpoint || (!old.Enabled && row.Enabled) {
		remote, err := s.Remote(row.APIURL)
		if err != nil {
			if integration.Status(err) == "network_denied" {
				return nil, ErrNetworkPolicy
			}
			return nil, ErrInvalid
		}
		key, err := s.Secrets.Decrypt(row.AdminKeyCipher)
		if err != nil {
			return nil, err
		}
		if err := remote.ValidatePlatformKey(ctx, key); err != nil {
			var diagnostic *integration.PlatformKeyCheckError
			if errors.As(err, &diagnostic) {
				return nil, diagnostic
			}
			switch integration.Status(err) {
			case "network_denied":
				return nil, ErrNetworkPolicy
			case "unsupported", "unexpected":
				return nil, ErrAPIUnsupported
			}
			return nil, ErrAdminKey
		}
	}
	if err := s.Store.SaveInstance(ctx, row, previous); err != nil {
		return nil, err
	}
	return s.view(ctx, row, includeLangfuse)
}

func (s *Service) Remove(ctx context.Context, id uint64) error {
	row, err := s.authorizedInstance(ctx, id)
	if err != nil {
		return err
	}
	return s.Store.RemoveInstance(ctx, id, row.Revision)
}
