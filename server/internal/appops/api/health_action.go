package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type HealthAction struct {
	Service *application.HealthSnapshotAction `inject:"T"`
}

func (a *HealthAction) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/health-snapshot", a.Read).RequiredPermissionCode("appops:read"))
}
func (a *HealthAction) Read(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	result, err := a.Service.Read(rc.MetaCtx, id, []byte(`{}`))
	biz.ErrIsNil(err)
	rc.ResData = result
}
