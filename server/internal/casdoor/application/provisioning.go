package application

import (
	"context"
	"net/mail"
	"slices"
	"strings"
	"unicode"

	"mayfly-go/internal/casdoor/domain/directory"
	"mayfly-go/internal/casdoor/domain/entity"
	"mayfly-go/internal/casdoor/imsg"
	"mayfly-go/pkg/errorx"
)

// ProvisioningUser contains only the Casdoor identity fields needed to link an
// account and the client ID of the application checked during the live read.
type ProvisioningUser struct {
	ObjectID    string
	SourceID    string
	Username    string
	Email       string
	ClientID    string
	ProviderURL string
}

type provisioningDirectory interface {
	FindApplication(context.Context, uint64, uint64) (*entity.Application, error)
	FindUser(context.Context, uint64, uint64) (*entity.User, error)
}

type provisioningGateway interface {
	ProvisioningReader(context.Context, directory.ProbeConfig, string) (directory.ProvisioningReader, error)
}

type provisioningApplicationSelection struct {
	organization *entity.ServiceOrganization
	application  *entity.Application
	directory    provisioningDirectory
}

// ProvisioningApplication verifies that the selected snapshot still refers to
// the same enabled, organization-scoped Casdoor application.
func (s *ServiceManager) ProvisioningApplication(ctx context.Context, serviceID, organizationID, appID uint64) error {
	selection, err := s.selectProvisioningApplication(ctx, serviceID, organizationID, appID)
	if err != nil {
		return err
	}
	reader, _, err := s.provisioningReader(ctx, serviceID, selection.organization.Name)
	if err != nil {
		return err
	}
	if _, err := readProvisioningApplication(ctx, reader, selection); err != nil {
		return err
	}
	return nil
}

func (s *ServiceManager) ResolveProvisioningUser(ctx context.Context, serviceID, organizationID, appID, userID uint64) (*ProvisioningUser, error) {
	selection, err := s.selectProvisioningApplication(ctx, serviceID, organizationID, appID)
	if err != nil {
		return nil, err
	}
	org := selection.organization
	snapshot, err := selection.directory.FindUser(ctx, org.ConnectionID, userID)
	if err != nil || snapshot == nil || snapshot.Enabled < 0 || snapshot.Organization != org.Name ||
		!validCasdoorIDPart(snapshot.Username) || snapshot.ObjectId != org.Name+"/"+snapshot.Username {
		return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningAccountUnverified)
	}
	reader, providerURL, err := s.provisioningReader(ctx, serviceID, org.Name)
	if err != nil {
		return nil, err
	}
	app, err := readProvisioningApplication(ctx, reader, selection)
	if err != nil {
		return nil, err
	}
	if err := verifyProvisioningOrganization(ctx, reader, org); err != nil {
		return nil, err
	}
	user, err := reader.ProvisioningAccount(ctx, snapshot.ObjectId)
	if err != nil || !matchesProvisioningAccount(user, snapshot) {
		return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningAccountUnverified)
	}
	if !allowsApplicationTag(app.Tags, user.Tag) {
		return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningAdmissionUnverified)
	}
	// Casdoor CheckLoginPermission admits organization administrators before evaluating
	// application permission rules. Only the scoped live account can supply this proof.
	if user.IsAdmin == nil || !*user.IsAdmin {
		permissions, err := reader.ApplicationPermissions(ctx)
		if err != nil || !allowsDefaultApplicationAdmission(permissions, org.Name, app.Name) {
			return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningAdmissionUnverified)
		}
	}
	return &ProvisioningUser{
		ObjectID: snapshot.ObjectId, SourceID: user.ID, Username: user.Name,
		Email: user.Email, ClientID: app.ClientID, ProviderURL: providerURL,
	}, nil
}

func (s *ServiceManager) selectProvisioningApplication(ctx context.Context, serviceID, organizationID, appID uint64) (*provisioningApplicationSelection, error) {
	org, err := s.Organization(ctx, serviceID, organizationID, false)
	if err != nil {
		return nil, err
	}
	query, ok := s.deps.Query.(provisioningDirectory)
	if !ok || org == nil || !validCasdoorIDPart(org.Name) || org.SourceID != "admin/"+org.Name {
		return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningApplicationUnverified)
	}
	app, err := query.FindApplication(ctx, org.ConnectionID, appID)
	if err != nil || app == nil || app.Enabled < 0 || app.SourceId == "" || app.Organization != org.Name ||
		!validCasdoorIDPart(app.AppOwner) || !validCasdoorIDPart(app.Name) || app.ClientId == "" {
		return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningApplicationUnverified)
	}
	return &provisioningApplicationSelection{organization: org, application: app, directory: query}, nil
}

func (s *ServiceManager) provisioningReader(ctx context.Context, serviceID uint64, organization string) (directory.ProvisioningReader, string, error) {
	gateway, ok := s.gateway.(provisioningGateway)
	if !ok {
		return nil, "", errorx.NewBizI(ctx, imsg.ErrProvisioningAdmissionUnverified)
	}
	_, cfg, err := s.config(ctx, serviceID)
	if err != nil {
		return nil, "", errorx.NewBizI(ctx, imsg.ErrProvisioningAdmissionUnverified)
	}
	reader, err := gateway.ProvisioningReader(ctx, cfg, organization)
	if err != nil || reader == nil {
		return nil, "", errorx.NewBizI(ctx, imsg.ErrProvisioningAdmissionUnverified)
	}
	return reader, cfg.ServerURL, nil
}

func readProvisioningApplication(ctx context.Context, reader directory.ProvisioningReader, s *provisioningApplicationSelection) (*directory.ProvisioningApplication, error) {
	snapshot := s.application
	id := snapshot.AppOwner + "/" + snapshot.Name
	live, err := reader.ProvisioningApplication(ctx, id)
	if err != nil || live == nil || live.Owner != snapshot.AppOwner || live.Name != snapshot.Name ||
		live.Organization != s.organization.Name || live.ClientID != snapshot.ClientId ||
		(live.ID != "" && live.ID != snapshot.SourceId) || (live.ID == "" && snapshot.SourceId != id) ||
		!knownFalse(live.DisableSignin) || !knownFalse(live.Shared) || !knownEmpty(live.IPWhitelist) ||
		(live.TokenFormat != "JWT" && live.TokenFormat != "JWT-Standard") ||
		(len(live.TokenFields) > 0 && !slices.Contains(live.TokenFields, "Email")) {
		return nil, errorx.NewBizI(ctx, imsg.ErrProvisioningApplicationUnverified)
	}
	return live, nil
}

func verifyProvisioningOrganization(ctx context.Context, reader directory.ProvisioningReader, snapshot *entity.ServiceOrganization) error {
	live, err := reader.ProvisioningOrganization(ctx, snapshot.SourceID)
	if err != nil || live == nil || live.Owner != "admin" || live.Name != snapshot.Name ||
		!knownFalse(live.DisableSignin) || !knownEmpty(live.IPWhitelist) {
		return errorx.NewBizI(ctx, imsg.ErrProvisioningAdmissionUnverified)
	}
	return nil
}

func matchesProvisioningAccount(live *directory.ProvisioningAccount, snapshot *entity.User) bool {
	if live == nil || live.Owner != snapshot.Organization || live.Name != snapshot.Username ||
		!validCasdoorIDPart(live.ID) || !knownFalse(live.Forbidden) || !knownFalse(live.Deleted) ||
		!knownEmpty(live.IPWhitelist) || live.EmailVerified == nil || !*live.EmailVerified || live.Email != snapshot.Email {
		return false
	}
	// Existing directory snapshots prefer uuid over id. Match the same live
	// field before returning the raw native id. Never adopt a name fallback.
	sourceID := live.ID
	if live.UUID != "" {
		sourceID = live.UUID
	}
	if sourceID != snapshot.SourceId {
		return false
	}
	address, err := mail.ParseAddress(live.Email)
	return err == nil && address.Name == "" && address.Address == live.Email
}

func allowsApplicationTag(applicationTags []string, userTags string) bool {
	if len(applicationTags) == 0 {
		return true
	}
	for _, tag := range strings.Split(userTags, ",") {
		if tag = strings.TrimSpace(tag); tag != "" && slices.Contains(applicationTags, tag) {
			return true
		}
	}
	return false
}

// Without applicable rules Casdoor grants its default login admission.
// Matching role, group or user policies requires Casdoor's evaluator, which
// the directory API does not expose for checking a different user.
func allowsDefaultApplicationAdmission(rules []directory.ApplicationPermission, organization, app string) bool {
	if rules == nil {
		return false
	}
	for _, rule := range rules {
		if rule.Owner != organization || rule.Name == "" || rule.ResourceType == "" {
			return false
		}
		if rule.ResourceType != "Application" || knownFalse(rule.Enabled) {
			continue
		}
		if rule.Enabled == nil || rule.State == nil {
			return false
		}
		if *rule.State == "Approved" && (slices.Contains(rule.Resources, "*") || slices.Contains(rule.Resources, app)) {
			return false
		}
	}
	return true
}

func validCasdoorIDPart(value string) bool {
	return value != "" && len(value) <= 128 && strings.TrimSpace(value) == value &&
		!strings.ContainsRune(value, '/') && strings.IndexFunc(value, unicode.IsControl) < 0
}

func knownFalse(value *bool) bool   { return value != nil && !*value }
func knownEmpty(value *string) bool { return value != nil && *value == "" }
