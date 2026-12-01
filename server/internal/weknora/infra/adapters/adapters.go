package adapters

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	casdoorapp "mayfly-go/internal/casdoor/application"
	machineapp "mayfly-go/internal/machine/application"
	machineentity "mayfly-go/internal/machine/domain/entity"
	"mayfly-go/internal/pkg/config"
	"mayfly-go/internal/pkg/consts"
	tagapp "mayfly-go/internal/tag/application"
	tagentity "mayfly-go/internal/tag/domain/entity"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type Directory struct {
	Manager func() *casdoorapp.ServiceManager
}

func (d Directory) Scope(ctx context.Context, service, org uint64) error {
	_, err := d.Manager().Organization(ctx, service, org, false)
	return err
}

func (d Directory) Application(ctx context.Context, service, org, app uint64) error {
	return d.Manager().ProvisioningApplication(ctx, service, org, app)
}

func (d Directory) Users(ctx context.Context, service, org uint64, keyword string, page, size int) ([]integration.DirectoryUser, int64, error) {
	rows, total, err := d.Manager().Users(ctx, service, org, keyword, page, size)
	if err != nil {
		return nil, 0, err
	}
	users := make([]integration.DirectoryUser, 0, len(rows))
	for _, row := range rows {
		users = append(users, integration.DirectoryUser{ID: row.Id, Username: row.Username, DisplayName: row.DisplayName, Email: row.Email, Enabled: row.Enabled, Present: row.Present, LastSyncAt: row.LastSyncAt})
	}
	return users, total, nil
}

func (d Directory) Resolve(ctx context.Context, service, org, app, id uint64) (integration.SourceUser, error) {
	u, err := d.Manager().ResolveProvisioningUser(ctx, service, org, app, id)
	if err != nil {
		return integration.SourceUser{}, err
	}
	return integration.SourceUser{ObjectID: u.ObjectID, SourceID: u.SourceID, Username: u.Username, Email: u.Email, ClientID: u.ClientID, ProviderURL: u.ProviderURL}, nil
}

type HostAccess struct{}

func (HostAccess) Check(ctx context.Context, id uint64) error {
	_, err := (HostAccess{}).Describe(ctx, id)
	return err
}

func (HostAccess) Describe(ctx context.Context, id uint64) (integration.HostOption, error) {
	operator := contextx.GetLoginAccount(ctx)
	if operator == nil || operator.Id == 0 || id == 0 {
		return integration.HostOption{}, integration.ErrDenied
	}
	machine, err := machineapp.GetMachineApp().GetById(id)
	if model.IsNotFound(err) {
		return integration.HostOption{}, integration.ErrDenied
	}
	if err != nil {
		return integration.HostOption{}, err
	}
	if machine == nil {
		return integration.HostOption{}, integration.ErrDenied
	}
	if operator.Id != consts.AdminId {
		if err := tagapp.GetTagTreeApp().CanAccessByCode(ctx, int8(tagentity.TagTypeMachine), machine.Code); err != nil {
			return integration.HostOption{}, integration.ErrDenied
		}
	}
	return hostOption(machine), nil
}

func hostOption(machine *machineentity.Machine) integration.HostOption {
	return integration.HostOption{ID: machine.Id, Name: machine.Name, IP: machine.Ip}
}

func (HostAccess) List(ctx context.Context, keyword string, page, size int) ([]integration.HostOption, int64, error) {
	operator := contextx.GetLoginAccount(ctx)
	if operator == nil || operator.Id == 0 {
		return nil, 0, integration.ErrDenied
	}
	query := &machineentity.MachineQuery{Keyword: keyword, PageParam: model.PageParam{PageNum: page, PageSize: size}}
	if operator.Id != consts.AdminId {
		query.Codes = tagapp.GetTagTreeApp().GetAccountResourceCodes(operator.Id, "", tagentity.TagTypeMachine)
		if len(query.Codes) == 0 {
			return []integration.HostOption{}, 0, nil
		}
	}
	result, err := machineapp.GetMachineApp().GetMachineList(query)
	if err != nil {
		return nil, 0, err
	}
	options := make([]integration.HostOption, 0, len(result.List))
	for _, machine := range result.List {
		options = append(options, hostOption(machine))
	}
	return options, result.Total, nil
}

type Secrets struct{ Config config.Aes }

func (s Secrets) Encrypt(value string) (string, error) {
	aead, err := s.aead()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nil, nil, []byte(value), nil)), nil
}

func (s Secrets) Decrypt(ciphertext string) (string, error) {
	aead, err := s.aead()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	data, err := aead.Open(nil, nil, raw, nil)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s Secrets) aead() (cipher.AEAD, error) {
	switch len(s.Config.Key) {
	case 16, 24, 32:
	default:
		return nil, errors.New("weknora encryption key is unavailable")
	}
	key := hmac.New(sha256.New, []byte(s.Config.Key))
	if _, err := key.Write([]byte("mayfly/weknora/credential/v1")); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
