package api

import (
	"encoding/json"
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type Templates struct {
	Template  *application.TemplateService      `inject:"T"`
	Config    *application.ConfigPreviewService `inject:"T"`
	Ownership *application.TemplateOwnership    `inject:"T"`
	Catalog   *actioncatalog.Catalog            `inject:"T"`
}

type newTemplateForm struct {
	Code string `json:"code"`
}
type templateForm struct {
	Version string                `json:"version"`
	Steps   []entity.TemplateStep `json:"steps"`
}
type templateVersionView struct {
	TemplateID uint64                `json:"templateId"`
	Version    string                `json:"version"`
	Digest     string                `json:"digest"`
	Steps      []entity.TemplateStep `json:"steps"`
}

func (a *Templates) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/actions", a.Actions).RequiredPermissionCode("appops:read"), req.NewGet("/templates", a.List).RequiredPermissionCode("appops:read"), req.NewPost("/templates", a.Create).RequiredPermissionCode("appops:manage"), req.NewGet("/templates/:id/versions/:version", a.GetVersion).RequiredPermissionCode("appops:read"), req.NewPost("/templates/:id/versions", a.Publish).RequiredPermissionCode("appops:manage"), req.NewPost("/templates/:id/preview", a.PreviewTemplate).RequiredPermissionCode("appops:manage"), req.NewGet("/instances/:id/config-preview", a.Preview).RequiredPermissionCode("appops:read"))
}
func (a *Templates) PreviewTemplate(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	form := rc.BindJson[templateForm]()
	row, err := a.Template.Preview(rc.MetaCtx, id, form.Version, form.Steps)
	biz.ErrIsNil(err)
	view, err := versionView(row)
	biz.ErrIsNil(err)
	rc.ResData = view
}

type actionView struct {
	Action             string `json:"action"`
	ActionVersion      string `json:"actionVersion"`
	ParameterSchemaRef string `json:"parameterSchemaRef"`
	SchemaVersion      string `json:"schemaVersion"`
	Capability         string `json:"capability"`
}

func (a *Templates) Actions(rc *req.Ctx) {
	rows := make([]actionView, 0)
	if a.Catalog != nil {
		for _, d := range a.Catalog.Definitions() {
			rows = append(rows, actionView{d.Code, d.Version, d.SchemaRef, d.SchemaVersion, d.Capability})
		}
	}
	rc.ResData = rows
}

func (a *Templates) List(rc *req.Ctx) {
	rows, err := a.Ownership.List(rc.MetaCtx)
	biz.ErrIsNil(err)
	rc.ResData = rows
}

func (a *Templates) Create(rc *req.Ctx) {
	form := rc.BindJson[newTemplateForm]()
	id, err := a.Ownership.Create(rc.MetaCtx, form.Code)
	biz.ErrIsNil(err)
	rc.ResData = id
}
func versionView(row entity.TemplateVersion) (templateVersionView, error) {
	var steps []entity.TemplateStep
	if err := json.Unmarshal([]byte(row.StepsJSON), &steps); err != nil {
		return templateVersionView{}, err
	}
	return templateVersionView{TemplateID: row.TemplateID, Version: row.Version, Digest: row.Digest, Steps: steps}, nil
}
func (a *Templates) Publish(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	form := rc.BindJson[templateForm]()
	row, err := a.Template.Publish(rc.MetaCtx, id, form.Version, form.Steps)
	biz.ErrIsNil(err)
	view, err := versionView(row)
	biz.ErrIsNil(err)
	rc.ResData = view
}
func (a *Templates) GetVersion(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	row, err := a.Template.GetVersion(rc.MetaCtx, id, rc.PathParam("version"))
	biz.ErrIsNil(err)
	view, err := versionView(row)
	biz.ErrIsNil(err)
	rc.ResData = view
}
func (a *Templates) Preview(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	preview, err := a.Config.Preview(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = preview
}
