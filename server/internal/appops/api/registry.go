package api

import (
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"

	"github.com/spf13/cast"
)

type Registry struct {
	Service *application.RegistryService `inject:"T"`
}

func (a *Registry) ReqConfs() *req.Confs {
	return req.NewConfs("/appops",
		req.NewGet("/applications", a.Applications).RequiredPermissionCode("appops:read"),
		req.NewGet("/instances", a.Instances).RequiredPermissionCode("appops:read"),
		req.NewGet("/instances/:id", a.Instance).RequiredPermissionCode("appops:read"),
		req.NewGet("/instances/:id/capabilities", a.Capabilities).RequiredPermissionCode("appops:read"),
		req.NewPost("/instances/:id/capabilities/verify", a.VerifyCapabilities).RequiredPermissionCode("appops:manage"),
		req.NewPost("/applications", a.CreateApplication).RequiredPermissionCode("appops:manage"),
		req.NewPut("/applications/:id", a.UpdateApplication).RequiredPermissionCode("appops:manage"),
		req.NewPost("/instances", a.CreateInstance).RequiredPermissionCode("appops:manage"),
		req.NewPut("/instances/:id", a.UpdateInstance).RequiredPermissionCode("appops:manage"),
	)
}

type applicationForm struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status string `json:"status"`
}
type instanceForm struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	ApplicationID  uint64 `json:"applicationId"`
	MachineID      uint64 `json:"machineId"`
	AppVersion     string `json:"appVersion"`
	AdapterVersion string `json:"adapterVersion"`
}

func (a *Registry) saveApplication(rc *req.Ctx, id uint64) {
	f := rc.BindJson[applicationForm]()
	value, err := a.Service.SaveDefinition(rc.MetaCtx, entity.AppDefinition{ID: id, Code: f.Code, Name: f.Name, Status: f.Status})
	biz.ErrIsNil(err)
	rc.ResData = value
}
func (a *Registry) CreateApplication(rc *req.Ctx) { a.saveApplication(rc, 0) }
func (a *Registry) UpdateApplication(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	a.saveApplication(rc, id)
}
func (a *Registry) saveInstance(rc *req.Ctx, id uint64) {
	f := rc.BindJson[instanceForm]()
	value, err := a.Service.SaveLocalInstance(rc.MetaCtx, entity.AppInstance{ID: id, Code: f.Code, Name: f.Name, ApplicationID: f.ApplicationID, MachineID: f.MachineID, AppVersion: f.AppVersion, AdapterVersion: f.AdapterVersion})
	biz.ErrIsNil(err)
	rc.ResData = value
}
func (a *Registry) CreateInstance(rc *req.Ctx) { a.saveInstance(rc, 0) }
func (a *Registry) UpdateInstance(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	a.saveInstance(rc, id)
}

func (a *Registry) Applications(rc *req.Ctx) {
	rows, err := a.Service.Applications(rc.MetaCtx)
	biz.ErrIsNil(err)
	rc.ResData = rows
}
func (a *Registry) Instances(rc *req.Ctx) {
	rows, err := a.Service.Instances(rc.MetaCtx)
	biz.ErrIsNil(err)
	rc.ResData = rows
}
func (a *Registry) Instance(rc *req.Ctx) {
	row, err := a.Service.Instance(rc.MetaCtx, cast.ToUint64(rc.PathParam("id")))
	biz.ErrIsNil(err)
	rc.ResData = row
}
func (a *Registry) Capabilities(rc *req.Ctx) {
	rows, err := a.Service.Capabilities(rc.MetaCtx, cast.ToUint64(rc.PathParam("id")))
	biz.ErrIsNil(err)
	rc.ResData = rows
}

func (a *Registry) VerifyCapabilities(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	biz.ErrIsNil(a.Service.VerifyConfiguredCapabilities(rc.MetaCtx, id))
	rows, err := a.Service.Capabilities(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = rows
}
