package api

import (
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type IdentityRegistration struct {
	Service *application.IdentityRegistrationService `inject:"T"`
}
type identityRegistrationForm struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}

func (a *IdentityRegistration) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewPost("/identity/registrations", a.Register).RequiredPermissionCode("appops:identity-admin"))
}
func (a *IdentityRegistration) Register(rc *req.Ctx) {
	form := rc.BindJson[identityRegistrationForm]()
	if a.Service == nil {
		biz.ErrIsNil(errors.New("identity source unavailable"))
		return
	}
	biz.ErrIsNil(a.Service.Register(rc.MetaCtx, form.Issuer, form.Subject))
}
