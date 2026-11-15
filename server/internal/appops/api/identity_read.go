package api

import (
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
	"strconv"
)

type IdentityRead struct {
	Service *application.IdentityReadService `inject:"T"`
}
type identityLookupForm struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}
type grantLookupForm struct {
	InstanceID string `json:"instanceId"`
	GrantID    string `json:"grantId"`
}

func (a *IdentityRead) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewPost("/identity/lookup", a.Lookup).RequiredPermissionCode("appops:identity-admin"), req.NewGet("/identity/users/:id", a.User).RequiredPermissionCode("appops:identity-admin"), req.NewPost("/identity/grant", a.Grant).RequiredPermissionCode("appops:identity-admin"))
}
func (a *IdentityRead) Lookup(rc *req.Ctx) {
	form := rc.BindJson[identityLookupForm]()
	v, err := a.Service.Identity(rc.MetaCtx, form.Issuer, form.Subject)
	biz.ErrIsNil(err)
	rc.ResData = v
}
func (a *IdentityRead) User(rc *req.Ctx) {
	id, err := strconv.ParseUint(rc.PathParam("id"), 10, 64)
	biz.ErrIsNil(err)
	v, err := a.Service.User(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = v
}
func (a *IdentityRead) Grant(rc *req.Ctx) {
	form := rc.BindJson[grantLookupForm]()
	id, err := strconv.ParseUint(form.InstanceID, 10, 64)
	biz.ErrIsNil(err)
	biz.IsTrue(strconv.FormatUint(id, 10) == form.InstanceID, "invalid instance id")
	v, err := a.Service.Grant(rc.MetaCtx, id, form.GrantID)
	biz.ErrIsNil(err)
	rc.ResData = v
}
