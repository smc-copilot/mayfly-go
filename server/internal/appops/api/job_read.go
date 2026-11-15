package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type JobRead struct {
	Service *application.JobReadService `inject:"T"`
}

func (a *JobRead) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/jobs/:id", a.Get).RequiredPermissionCode("appops:read"), req.NewGet("/instances/:id/jobs", a.List).RequiredPermissionCode("appops:read"))
}
func (a *JobRead) List(rc *req.Ctx) {
	limit := 20
	if rc.Query("limit") != "" {
		n, err := cast.ToIntE(rc.Query("limit"))
		biz.ErrIsNil(err)
		limit = n
	}
	cursor, err := cast.ToUint64E(rc.Query("cursor"))
	if rc.Query("cursor") == "" {
		cursor = 0
		err = nil
	}
	biz.ErrIsNil(err)
	result, err := a.Service.List(rc.MetaCtx, cast.ToUint64(rc.PathParam("id")), cursor, limit)
	biz.ErrIsNil(err)
	rc.ResData = result
}
func (a *JobRead) Get(rc *req.Ctx) {
	result, err := a.Service.Get(rc.MetaCtx, rc.PathParam("id"))
	biz.ErrIsNil(err)
	rc.ResData = result
}
