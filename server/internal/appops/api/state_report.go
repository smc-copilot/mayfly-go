package api

import (
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"

	"github.com/spf13/cast"
)

type StateReport struct {
	Service *application.StateReportService `inject:"T"`
}

func (a *StateReport) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/state-report", a.Report).RequiredPermissionCode("appops:read"))
}
func (a *StateReport) Report(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	result, err := a.Service.Report(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = result
}
