package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type UsageCoverage struct {
	Service *application.UsageCoverageService `inject:"T"`
}

func (a *UsageCoverage) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/usage-coverage", a.Read).RequiredPermissionCode("appops:read"))
}
func (a *UsageCoverage) Read(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	out, err := a.Service.Read(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = out
}
