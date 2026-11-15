package api

import (
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
)

type PublicGrants struct {
	Service *application.PublicGrantService `inject:"T"`
}
type publicGrantForm struct {
	SubjectType   string `json:"subjectType"`
	SubjectID     string `json:"subjectId"`
	ResourceID    string `json:"resourceId"`
	ResourceScope string `json:"resourceScope"`
	Action        string `json:"action"`
}

func (a *PublicGrants) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewPost("/public-grant-intents", a.Create).RequiredPermissionCode("appops:identity-admin"))
}
func (a *PublicGrants) Create(rc *req.Ctx) {
	form := rc.BindJson[publicGrantForm]()
	id, err := a.Service.CreatePending(rc.MetaCtx, entity.SubjectRef{Type: form.SubjectType, ID: form.SubjectID}, entity.TargetRef{Type: "resource", ID: form.ResourceID, ResourceScope: form.ResourceScope}, entity.ActionCode(form.Action))
	biz.ErrIsNil(err)
	rc.ResData = id
}
