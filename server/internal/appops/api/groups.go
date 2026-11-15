package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type Groups struct {
	Service *application.GroupService     `inject:"T"`
	Diff    *application.GroupDiffService `inject:"T"`
}
type groupForm struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
type memberForm struct {
	UserID uint64 `json:"userId"`
	Active *bool  `json:"active"`
}
type mappingForm struct {
	InstanceID uint64 `json:"instanceId"`
	Kind       string `json:"kind"`
	RemoteRef  string `json:"remoteRef"`
}

func (a *Groups) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/groups", a.List).RequiredPermissionCode("appops:identity-admin"), req.NewGet("/groups/management-status", a.ManagementStatus).RequiredPermissionCode("appops:identity-admin"), req.NewGet("/groups/:id/members", a.Members).RequiredPermissionCode("appops:identity-admin"), req.NewGet("/groups/:id/mappings", a.Mappings).RequiredPermissionCode("appops:identity-admin"), req.NewGet("/groups/:id/instances/:instanceId/diff", a.Preview).RequiredPermissionCode("appops:identity-admin"), req.NewPost("/groups", a.Create).RequiredPermissionCode("appops:identity-admin"), req.NewPut("/groups/:id", a.Update).RequiredPermissionCode("appops:identity-admin"), req.NewPut("/groups/:id/members", a.SetMember).RequiredPermissionCode("appops:identity-admin"), req.NewPost("/groups/:id/mappings", a.AddMapping).RequiredPermissionCode("appops:identity-admin"))
}
func (a *Groups) ManagementStatus(rc *req.Ctx) {
	status, err := a.Service.ManagementStatus(rc.MetaCtx)
	biz.ErrIsNil(err)
	rc.ResData = status
}
func (a *Groups) Preview(rc *req.Ctx) {
	groupID := cast.ToUint64(rc.PathParam("id"))
	instanceID := cast.ToUint64(rc.PathParam("instanceId"))
	result, err := a.Diff.Preview(rc.MetaCtx, groupID, instanceID)
	biz.ErrIsNil(err)
	rc.ResData = result
}
func (a *Groups) Update(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	form := rc.BindJson[struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}]()
	biz.ErrIsNil(a.Service.Update(rc.MetaCtx, id, form.Name, form.Status))
}
func (a *Groups) List(rc *req.Ctx) {
	rows, err := a.Service.List(rc.MetaCtx)
	biz.ErrIsNil(err)
	rc.ResData = rows
}
func (a *Groups) Members(rc *req.Ctx) {
	rows, err := a.Service.Members(rc.MetaCtx, cast.ToUint64(rc.PathParam("id")))
	biz.ErrIsNil(err)
	rc.ResData = rows
}
func (a *Groups) Mappings(rc *req.Ctx) {
	rows, err := a.Service.Mappings(rc.MetaCtx, cast.ToUint64(rc.PathParam("id")))
	biz.ErrIsNil(err)
	rc.ResData = rows
}
func (a *Groups) Create(rc *req.Ctx) {
	form := rc.BindJson[groupForm]()
	id, err := a.Service.Create(rc.MetaCtx, form.Code, form.Name)
	biz.ErrIsNil(err)
	rc.ResData = id
}
func (a *Groups) SetMember(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	form := rc.BindJson[memberForm]()
	biz.IsTrue(form.Active != nil, "membership state required")
	biz.ErrIsNil(a.Service.SetMember(rc.MetaCtx, id, form.UserID, *form.Active))
}
func (a *Groups) AddMapping(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	form := rc.BindJson[mappingForm]()
	biz.ErrIsNil(a.Service.AddMapping(rc.MetaCtx, id, form.InstanceID, form.Kind, form.RemoteRef))
}
