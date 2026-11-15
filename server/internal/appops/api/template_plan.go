package api

import (
	"encoding/json"
	"github.com/spf13/cast"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
	"strconv"
)

type TemplatePlans struct {
	Service *application.TemplatePlanPreparation `inject:"T"`
}
type templatePlanForm struct {
	Version    string          `json:"version"`
	StepID     string          `json:"stepId"`
	InstanceID string          `json:"instanceId"`
	Parameters json.RawMessage `json:"parameters"`
}
type templatePlanView struct {
	PlanID   string          `json:"planId"`
	PlanHash string          `json:"planHash"`
	Review   json.RawMessage `json:"review"`
}

func (a *TemplatePlans) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewPost("/templates/:id/plans", a.Prepare).RequiredPermissionCode("appops:execute"))
}
func (a *TemplatePlans) Prepare(rc *req.Ctx) {
	id := cast.ToUint64(rc.PathParam("id"))
	biz.IsTrue(id > 0, "invalid id")
	form := rc.BindJson[templatePlanForm]()
	instanceID, err := strconv.ParseUint(form.InstanceID, 10, 64)
	biz.IsTrue(err == nil && instanceID > 0 && strconv.FormatUint(instanceID, 10) == form.InstanceID, "invalid instance id")
	prepared, err := a.Service.Prepare(rc.MetaCtx, id, form.Version, form.StepID, instanceID, form.Parameters)
	biz.ErrIsNil(err)
	rc.ResData = templatePlanView{PlanID: prepared.Plan.PlanID, PlanHash: prepared.Plan.PlanHash, Review: json.RawMessage(prepared.Review)}
}
