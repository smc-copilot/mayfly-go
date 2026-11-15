package api

import (
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
	"mayfly-go/pkg/utils/stringx"
	"strconv"
)

// OperatorAdmin never accepts confirmation evidence from the request. The
// application service requires a configured trusted server-side evidence source.
type OperatorAdmin struct {
	Service *application.OperatorAdminService `inject:"T"`
}
type operatorConfirmationForm struct {
	AccountID string `json:"accountId"`
	SubjectID string `json:"subjectId"`
}

func (a *OperatorAdmin) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewPost("/identity/operator-confirmations", a.Confirm).RequiredPermissionCode("appops:identity-admin"))
}
func (a *OperatorAdmin) Confirm(rc *req.Ctx) {
	form := rc.BindJson[operatorConfirmationForm]()
	id, err := strconv.ParseUint(form.AccountID, 10, 64)
	biz.ErrIsNil(err)
	biz.IsTrue(id > 0 && strconv.FormatUint(id, 10) == form.AccountID, "invalid account id")
	employee, err := strconv.ParseUint(form.SubjectID, 10, 64)
	biz.ErrIsNil(err)
	biz.IsTrue(employee > 0 && strconv.FormatUint(employee, 10) == form.SubjectID, "invalid employee id")
	if a.Service == nil {
		biz.ErrIsNil(errors.New("trusted identity confirmation unavailable"))
		return
	}
	err = a.Service.ConfirmMapping(rc.MetaCtx, stringx.RandUUID(), id, entity.SubjectRef{Type: "employee", ID: form.SubjectID})
	biz.ErrIsNil(err)
}
