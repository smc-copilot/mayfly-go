package api

import (
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type TemplateManagementStatus struct {
	Service *application.TemplateManagementStatusService `inject:"T"`
}

func (a *TemplateManagementStatus) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/templates/management-status", a.Read).RequiredPermissionCode("appops:manage"))
}
func (a *TemplateManagementStatus) Read(rc *req.Ctx) {
	if a.Service == nil {
		biz.ErrIsNil(errors.New("template status unavailable"))
		return
	}
	out, err := a.Service.Read(rc.MetaCtx)
	biz.ErrIsNil(err)
	rc.ResData = out
}
