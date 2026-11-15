package api

import (
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/req"
	"strconv"
)

type GroupAudits struct {
	Service *application.GroupAuditService `inject:"T"`
}

func (a *GroupAudits) ReqConfs() *req.Confs {
	return req.NewConfs("/appops", req.NewGet("/groups/:id/audits", a.List).RequiredPermissionCode("appops:identity-admin"))
}
func (a *GroupAudits) List(rc *req.Ctx) {
	id, err := strconv.ParseUint(rc.PathParam("id"), 10, 64)
	biz.ErrIsNil(err)
	biz.IsTrue(id > 0, "invalid group id")
	cursor := uint64(0)
	raw := rc.Query("cursor")
	if raw != "" {
		cursor, err = strconv.ParseUint(raw, 10, 64)
		biz.ErrIsNil(err)
		biz.IsTrue(strconv.FormatUint(cursor, 10) == raw, "invalid cursor")
	}
	limit := 20
	raw = rc.Query("limit")
	if raw != "" {
		limit, err = strconv.Atoi(raw)
		biz.ErrIsNil(err)
	}
	if a.Service == nil {
		biz.ErrIsNil(errors.New("group audit unavailable"))
		return
	}
	rows, err := a.Service.List(rc.MetaCtx, id, cursor, limit)
	biz.ErrIsNil(err)
	rc.ResData = rows
}
