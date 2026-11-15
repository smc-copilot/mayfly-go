package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type AssetEvidence struct {
	Service *application.AssetEvidenceService `inject:"T"`
}

func (a *AssetEvidence) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/expert-asset", a.Expert).RequiredPermissionCode("appops:read"))
}
func (a *AssetEvidence) Expert(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	out, err := a.Service.Expert(rc.MetaCtx, id, rc.Query("userId"), rc.Query("expertId"))
	biz.ErrIsNil(err)
	rc.ResData = out
}
