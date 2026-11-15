package api

import (
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
	"strconv"
)

type MonitoringMetadata struct {
	Service *application.MonitoringMetadataService `inject:"T"`
}

func (a *MonitoringMetadata) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/monitoring-metadata", a.Read).RequiredPermissionCode("appops:read"))
}
func (a *MonitoringMetadata) Read(rc *req.Ctx) {
	id, err := strconv.ParseUint(rc.PathParam("id"), 10, 64)
	biz.ErrIsNil(err)
	biz.IsTrue(id > 0, "invalid instance id")
	if a.Service == nil {
		biz.ErrIsNil(errors.New("monitoring metadata unavailable"))
		return
	}
	view, err := a.Service.Read(rc.MetaCtx, id)
	biz.ErrIsNil(err)
	rc.ResData = view
}
