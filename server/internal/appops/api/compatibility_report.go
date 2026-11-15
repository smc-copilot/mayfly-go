package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type CompatibilityReport struct {
	Service *application.CompatibilityReportService `inject:"T"`
}

func (a *CompatibilityReport) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/adapter-compatibility", a.Read).RequiredPermissionCode("appops:read"))
}
func (a *CompatibilityReport) Read(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	out, err := a.Service.Read(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = out
}
