package api

import (
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type FailureControls struct {
	Service *application.FailureControlService `inject:"T"`
}
type failureDecisionForm struct {
	Action   string `json:"action"`
	Version  string `json:"version"`
	Revision uint64 `json:"revision,string"`
	Decision string `json:"decision"`
}

func (a *FailureControls) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/instances/:id/failure-control", a.Report).RequiredPermissionCode("appops:identity-admin"), req.NewPost("/instances/:id/failure-control/decisions", a.Decide).RequiredPermissionCode("appops:identity-admin"))
}
func (a *FailureControls) Report(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	out, err := a.Service.Report(rc.MetaCtx, id, rc.Query("action"), rc.Query("version"))
	biz.ErrIsNil(err)
	rc.ResData = out
}
func (a *FailureControls) Decide(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	f := rc.BindJson[failureDecisionForm]()
	biz.ErrIsNil(a.Service.Decide(rc.MetaCtx, id, f.Action, f.Version, f.Revision, f.Decision))
}
