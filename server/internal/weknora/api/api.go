package api

import (
	"errors"
	"net/http"
	"strconv"

	"mayfly-go/internal/weknora/application"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/domain/repository"
	"mayfly-go/internal/weknora/imsg"
	"mayfly-go/pkg/biz"
	"mayfly-go/pkg/errorx"
	"mayfly-go/pkg/i18n"
	"mayfly-go/pkg/req"
)

type API struct{ Service *application.Service }

const (
	base     = "/instances"
	instance = base + "/:id"
	langfuse = instance + "/langfuse"
	users    = instance + "/users"
)

type query struct {
	Keyword  string `form:"keyword"`
	PageNum  int    `form:"pageNum"`
	PageSize int    `form:"pageSize"`
}

type evidenceInput struct {
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
}

type prepareInput struct {
	UserID      uint64 `json:"userId,string"`
	Username    string `json:"username"`
	AccessToken string `json:"accessToken"`
}

type executeInput struct {
	OperationID uint64 `json:"operationId,string"`
	AccessToken string `json:"accessToken"`
}

func (a *API) ReqConfs() *req.Confs {
	return req.NewConfs("/weknora",
		req.NewGet("/hosts", a.hosts).RequiredPermissionCode("weknora:instance:save"),
		req.NewGet(base, a.list).RequiredPermissionCode("weknora:instance:base"),
		req.NewPost(base, a.save).RequiredPermissionCode("weknora:instance:save").Log(req.NewLogSaveI(imsg.LogInstance)),
		req.NewGet(instance, a.detail).RequiredPermissionCode("weknora:instance:base"),
		req.NewDelete(instance, a.remove).RequiredPermissionCode("weknora:instance:del").Log(req.NewLogSaveI(imsg.LogDelete)),
		req.NewPost(instance+"/check", a.refresh).RequiredPermissionCode("weknora:check:run"),
		req.NewGet(instance+"/runtime/queues", a.runtimeQueues).RequiredPermissionCode("weknora:instance:base"),
		req.NewGet(instance+"/audit-log", a.auditLog).RequiredPermissionCode("weknora:audit:base"),
		req.NewPost(langfuse, a.saveLangfuse).RequiredPermissionCode("weknora:langfuse:save").Log(req.NewLogSaveI(imsg.LogLangfuse)),
		req.NewPost(langfuse+"/test", a.testLangfuse).RequiredPermissionCode("weknora:langfuse:test"),
		req.NewPost(langfuse+"/evidence", a.evidence).RequiredPermissionCode("weknora:langfuse:save").Log(req.NewLogSaveI(imsg.LogLangfuse)),
		req.NewPost(instance+"/registered-users/query", a.registeredUsers).RequiredPermissionCode("weknora:registered-user:base"),
		req.NewGet(instance+"/spaces", a.spaces).RequiredPermissionCode("weknora:space:base"),
		req.NewGet(instance+"/spaces/:tenantId/members", a.members).RequiredPermissionCode("weknora:space-member:base"),
		req.NewGet(instance+"/spaces/:tenantId/owners", a.owners).RequiredPermissionCode("weknora:space-member:base"),
		req.NewGet(instance+"/spaces/:tenantId/knowledge-bases", a.knowledgeBases).RequiredPermissionCode("weknora:space-kb:base"),
		req.NewGet(instance+"/spaces/:tenantId/agents", a.agents).RequiredPermissionCode("weknora:space-agent:base"),
		req.NewGet(users, a.users).RequiredPermissionCode("weknora:user:base"),
		req.NewPost(users+"/prepare", a.prepare).RequiredPermissionCode("weknora:user:prepare").Log(req.NewLogSaveI(imsg.LogPrepare)),
		req.NewPost(users+"/execute", func(rc *req.Ctx) { a.run(rc, false) }).RequiredPermissionCode("weknora:user:provision").Log(req.NewLogSaveI(imsg.LogProvision)),
		req.NewPost(users+"/reconcile", func(rc *req.Ctx) { a.run(rc, true) }).RequiredPermissionCode("weknora:user:provision").Log(req.NewLogSaveI(imsg.LogReconcile)),
		req.NewGet(instance+"/operations", a.operations).RequiredPermissionCode("weknora:operation:base"),
	)
}

func respond[T any](rc *req.Ctx, value T, err error) {
	checkError(rc, err)
	rc.ResData = value
}

func checkError(rc *req.Ctx, err error) {
	if err == nil {
		return
	}
	var diagnostic *integration.PlatformKeyCheckError
	if errors.As(err, &diagnostic) {
		biz.ErrIsNil(platformKeyError(rc, diagnostic))
		return
	}
	var msg i18n.MsgId
	switch {
	case errors.Is(err, application.ErrDenied):
		msg = imsg.Denied
	case errors.Is(err, application.ErrInvalid):
		msg = imsg.Invalid
	case errors.Is(err, application.ErrDuplicate):
		msg = imsg.Duplicate
	case errors.Is(err, application.ErrNetworkPolicy):
		msg = imsg.NetworkPolicy
	case errors.Is(err, application.ErrAPIUnsupported):
		msg = imsg.APIUnsupported
	case errors.Is(err, repository.ErrMissing):
		msg = imsg.Missing
	case errors.Is(err, repository.ErrChanged):
		msg = imsg.Changed
	case errors.Is(err, application.ErrAdminKey):
		msg = imsg.AdminKey
	case errors.Is(err, application.ErrSource):
		msg = imsg.Source
	case errors.Is(err, application.ErrDisabled):
		msg = imsg.Disabled
	case errors.Is(err, application.ErrOperation):
		msg = imsg.Operation
	case errors.Is(err, application.ErrSession):
		msg = imsg.Session
	case errors.Is(err, application.ErrKeyChange):
		msg = imsg.KeyChange
	case errors.Is(err, application.ErrEvidence):
		msg = imsg.Evidence
	case errors.Is(err, application.ErrPolicy):
		msg = imsg.Policy
	case errors.Is(err, application.ErrOIDC):
		msg = imsg.OIDC
	default:
		var status integration.StatusError
		if errors.As(err, &status) {
			msg = imsg.Upstream
		}
	}
	if msg != 0 {
		biz.ErrIsNil(errorx.NewBizI(rc.MetaCtx, msg))
		return
	}
	biz.ErrIsNil(err)
}

func platformKeyError(rc *req.Ctx, diagnostic *integration.PlatformKeyCheckError) error {
	stage, capability := imsg.AdminKeyRuntimeStage, "system_runtime_read"
	switch diagnostic.Stage {
	case "tenants":
		stage, capability = imsg.AdminKeyTenantsStage, "system_tenants_read"
	case "audit":
		stage, capability = imsg.AdminKeyAuditStage, "system_audit_read"
	}
	label := i18n.TC(rc.MetaCtx, stage)
	switch integration.Status(diagnostic.Cause) {
	case "network_denied":
		return errorx.NewBizI(rc.MetaCtx, imsg.NetworkPolicy)
	case "auth_header_missing":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyMissingHeader, "stage", label)
	case "auth_failed":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyRejected, "stage", label)
	case "forbidden":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyCapability, "stage", label, "capability", capability)
	case "transport_failed":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyConnection, "stage", label)
	case "rate_limited":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyRateLimit, "stage", label)
	case "unsupported", "unexpected":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyContract, "stage", label)
	case "failed":
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKeyUnavailable, "stage", label)
	default:
		return errorx.NewBizI(rc.MetaCtx, imsg.AdminKey)
	}
}

func bind[T any](rc *req.Ctx) T {
	var input T
	// Malformed strings may contain credentials. Never surface the decoder error.
	request := rc.GetRequest()
	request.Body = http.MaxBytesReader(nil, request.Body, 64<<10)
	if err := rc.BindJSON(&input); err != nil {
		checkError(rc, application.ErrInvalid)
	}
	return input
}

func id(rc *req.Ctx) uint64 {
	number, err := strconv.ParseUint(rc.PathParam("id"), 10, 64)
	if err != nil || number == 0 {
		checkError(rc, application.ErrInvalid)
	}
	return number
}

func seeLangfuse(rc *req.Ctx) bool {
	return req.GetPermissionCodeRegistery().HasCode(rc.GetLoginAccount().Id, "weknora:langfuse:base")
}

func (a *API) list(rc *req.Ctx) {
	q := rc.BindQuery[query]()
	v, err := a.Service.List(rc.MetaCtx, q.Keyword, q.PageNum, q.PageSize)
	respond(rc, v, err)
}

func (a *API) hosts(rc *req.Ctx) {
	q := rc.BindQuery[query]()
	v, err := a.Service.Hosts(rc.MetaCtx, q.Keyword, q.PageNum, q.PageSize)
	respond(rc, v, err)
}
func (a *API) save(rc *req.Ctx) {
	f := bind[application.InstanceInput](rc)
	rc.ReqParam = map[string]any{"id": f.ID, "machineId": f.MachineID}
	v, err := a.Service.Save(rc.MetaCtx, f, seeLangfuse(rc))
	respond(rc, v, err)
}
func (a *API) detail(rc *req.Ctx) {
	v, err := a.Service.Detail(rc.MetaCtx, id(rc), seeLangfuse(rc))
	respond(rc, v, err)
}
func (a *API) remove(rc *req.Ctx) {
	instanceID := id(rc)
	rc.ReqParam = instanceID
	checkError(rc, a.Service.Remove(rc.MetaCtx, instanceID))
}
func (a *API) refresh(rc *req.Ctx) {
	v, err := a.Service.Refresh(rc.MetaCtx, id(rc), seeLangfuse(rc))
	respond(rc, v, err)
}
func (a *API) runtimeQueues(rc *req.Ctx) {
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.RuntimeQueues(rc.MetaCtx, id(rc))
	respond(rc, v, err)
}
func (a *API) auditLog(rc *req.Ctx) {
	if !req.GetPermissionCodeRegistery().HasCode(rc.GetLoginAccount().Id, "weknora:instance:base") {
		checkError(rc, application.ErrDenied)
	}
	q := rc.BindQuery[struct {
		AfterID uint64 `form:"afterId"`
	}]()
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.AuditLog(rc.MetaCtx, id(rc), q.AfterID)
	respond(rc, v, err)
}
func (a *API) saveLangfuse(rc *req.Ctx) {
	instanceID := id(rc)
	rc.ReqParam = instanceID
	v, err := a.Service.SaveLangfuse(rc.MetaCtx, instanceID, bind[application.LangfuseInput](rc))
	respond(rc, v, err)
}
func (a *API) testLangfuse(rc *req.Ctx) {
	v, err := a.Service.TestLangfuse(rc.MetaCtx, id(rc))
	respond(rc, v, err)
}
func (a *API) evidence(rc *req.Ctx) {
	instanceID := id(rc)
	f := bind[evidenceInput](rc)
	rc.ReqParam = instanceID
	v, err := a.Service.Evidence(rc.MetaCtx, instanceID, f.Kind, f.Evidence)
	respond(rc, v, err)
}
func (a *API) users(rc *req.Ctx) {
	q := rc.BindQuery[query]()
	v, err := a.Service.Users(rc.MetaCtx, id(rc), q.Keyword, q.PageNum, q.PageSize)
	respond(rc, v, err)
}
func (a *API) prepare(rc *req.Ctx) {
	instanceID := id(rc)
	f := bind[prepareInput](rc)
	rc.ReqParam = map[string]any{"instanceId": instanceID, "userId": f.UserID}
	v, err := a.Service.Prepare(rc.MetaCtx, instanceID, f.UserID, f.Username, f.AccessToken)
	respond(rc, v, err)
}
func (a *API) run(rc *req.Ctx, reconcile bool) {
	instanceID := id(rc)
	f := bind[executeInput](rc)
	rc.ReqParam = map[string]any{"instanceId": instanceID, "operationId": f.OperationID}
	v, err := a.Service.RunOperation(rc.MetaCtx, instanceID, f.OperationID, f.AccessToken, reconcile)
	respond(rc, v, err)
}
func (a *API) operations(rc *req.Ctx) {
	q := rc.BindQuery[query]()
	v, err := a.Service.Operations(rc.MetaCtx, id(rc), q.PageNum, q.PageSize)
	respond(rc, v, err)
}

func tenantID(rc *req.Ctx) uint64 {
	n, err := strconv.ParseUint(rc.PathParam("tenantId"), 10, 64)
	if err != nil || n == 0 {
		checkError(rc, application.ErrInvalid)
	}
	return n
}

func directoryRespond[T any](rc *req.Ctx, value T, err error) {
	if err != nil {
		var status integration.StatusError
		if errors.As(err, &status) {
			code := int16(614)
			msg := imsg.DirectoryFailure
			switch string(status) {
			case "auth_failed", "auth_header_missing":
				code = 610
				msg = imsg.DirectoryAuth
			case "forbidden":
				code = 611
				msg = imsg.DirectoryForbidden
			case "unsupported":
				code = 612
				msg = imsg.DirectoryUnsupported
			case "response_too_large":
				code = 613
				msg = imsg.DirectoryTooLarge
			}
			biz.ErrIsNil(errorx.NewBizCode(code, i18n.TC(rc.MetaCtx, msg)))
			return
		}
	}
	respond(rc, value, err)
}

func (a *API) registeredUsers(rc *req.Ctx) {
	f := bind[struct {
		AccessToken string `json:"accessToken"`
		Offset      int    `json:"offset"`
		Limit       int    `json:"limit"`
	}](rc)
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.RegisteredUsers(rc.MetaCtx, id(rc), f.AccessToken, f.Offset, f.Limit)
	directoryRespond(rc, v, err)
}

func (a *API) spaces(rc *req.Ctx) {
	q := rc.BindQuery[struct {
		Keyword  string `form:"keyword"`
		TenantID string `form:"tenantId"`
		Page     int    `form:"page"`
		PageSize int    `form:"pageSize"`
	}]()
	var tenant uint64
	if q.TenantID != "" {
		var err error
		tenant, err = strconv.ParseUint(q.TenantID, 10, 64)
		if err != nil || tenant == 0 {
			checkError(rc, application.ErrInvalid)
		}
	}
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.Spaces(rc.MetaCtx, id(rc), q.Keyword, tenant, q.Page, q.PageSize)
	directoryRespond(rc, v, err)
}

func (a *API) members(rc *req.Ctx) {
	q := rc.BindQuery[struct {
		Q        string `form:"q"`
		Page     int    `form:"page"`
		PageSize int    `form:"pageSize"`
	}]()
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.Members(rc.MetaCtx, id(rc), tenantID(rc), q.Q, q.Page, q.PageSize)
	directoryRespond(rc, v, err)
}

func (a *API) owners(rc *req.Ctx) {
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.Owners(rc.MetaCtx, id(rc), tenantID(rc))
	directoryRespond(rc, v, err)
}

func (a *API) agents(rc *req.Ctx) {
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.Agents(rc.MetaCtx, id(rc), tenantID(rc))
	directoryRespond(rc, v, err)
}

func (a *API) knowledgeBases(rc *req.Ctx) {
	rc.Header("Cache-Control", "no-store")
	v, err := a.Service.KnowledgeBases(rc.MetaCtx, id(rc), tenantID(rc))
	directoryRespond(rc, v, err)
}
