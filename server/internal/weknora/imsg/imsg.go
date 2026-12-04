package imsg

import "mayfly-go/pkg/i18n"

const (
	Invalid i18n.MsgId = 210001 + iota
	Denied
	Missing
	Changed
	AdminKey
	Source
	Disabled
	Operation
	Session
	KeyChange
	Evidence
	Policy
	OIDC
	Upstream
	LogInstance
	LogDelete
	LogLangfuse
	LogPrepare
	LogProvision
	LogReconcile
	Duplicate
	NetworkPolicy
	APIUnsupported
	AdminKeyRuntimeStage
	AdminKeyTenantsStage
	AdminKeyMissingHeader
	AdminKeyRejected
	AdminKeyCapability
	AdminKeyConnection
	AdminKeyRateLimit
	AdminKeyContract
	AdminKeyUnavailable
	AdminKeyAuditStage
	DirectoryAuth
	DirectoryForbidden
	DirectoryUnsupported
	DirectoryTooLarge
	DirectoryFailure
)

func init() {
	i18n.AppendLangMsg(i18n.Zh_CN, map[i18n.MsgId]string{
		DirectoryAuth:        "WeKnora 凭据无效或已过期",
		DirectoryForbidden:   "WeKnora 凭据缺少此目录的访问权限",
		DirectoryUnsupported: "当前 WeKnora 版本不支持此目录接口",
		DirectoryTooLarge:    "WeKnora 返回的数据超过大小限制",
		DirectoryFailure:     "读取 WeKnora 目录失败，请检查服务和网络",

		Invalid:               "WeKnora 配置或请求参数无效",
		Denied:                "无权访问该 WeKnora 实例或操作",
		Missing:               "WeKnora 记录不存在",
		Changed:               "WeKnora 配置已变化或正在执行初始化，请刷新后核对状态",
		AdminKey:              "WeKnora 管理员 API Key 校验失败，请检查平台密钥权限、地址和网络",
		Source:                "无法核验 Casdoor 来源账号、邮箱或应用权限",
		Disabled:              "当前 WeKnora 接入或 Langfuse 配置已停用",
		Operation:             "当前状态无法执行，请刷新预检或核对已有开户记录",
		Session:               "请提供有效的 WeKnora 系统管理员 Access Token",
		KeyChange:             "更改服务地址时请重新填写该地址的凭据",
		Evidence:              "请先验证 Langfuse 项目连接并按顺序登记部署和追踪",
		Policy:                "请在 WeKnora 系统设置中显式保存个人空间策略 create_personal",
		OIDC:                  "WeKnora 的 OIDC 授权入口与所选 Casdoor 应用不匹配",
		Upstream:              "WeKnora 上游检查失败，请检查权限、配置及连接状态",
		Duplicate:             "该 Mayfly 主机和管理 API 地址已登记",
		NetworkPolicy:         "此管理 API 地址未获 Mayfly 服务端网络策略允许，请检查允许的地址范围",
		APIUnsupported:        "此地址未返回所需的 WeKnora 管理 API，请检查部署版本和反向代理",
		AdminKeyRuntimeStage:  "读取运行队列",
		AdminKeyTenantsStage:  "查询空间目录",
		AdminKeyAuditStage:    "读取平台审计日志",
		AdminKeyMissingHeader: "WeKnora 在{{.stage}}时返回 HTTP 401，未收到认证信息。请检查反向代理是否转发 X-API-Key 请求头。",
		AdminKeyRejected:      "WeKnora 在{{.stage}}时返回 HTTP 401，未接受此 Key。请核对它是否由当前实例签发、是否已撤销或过期。",
		AdminKeyCapability:    "WeKnora 在{{.stage}}时返回 HTTP 403。请使用系统设置里的平台 API Key，并授予 {{.capability}} 权限。空间 API Key 无法调用该接口。",
		AdminKeyConnection:    "Mayfly 在{{.stage}}时未能连接到 WeKnora。请检查管理 API 地址和 Mayfly 到该地址的网络。",
		AdminKeyRateLimit:     "WeKnora 在{{.stage}}时限制了请求，请稍后重试。",
		AdminKeyContract:      "WeKnora 在{{.stage}}时未返回预期的管理 API 响应。请检查管理 API 地址和反向代理。",
		AdminKeyUnavailable:   "WeKnora 在{{.stage}}时返回服务端错误。请检查 WeKnora 服务日志。",
		LogInstance:           "保存 WeKnora 实例配置", LogDelete: "移除 WeKnora 实例登记", LogLangfuse: "更新 WeKnora Langfuse 配置",
		LogPrepare: "预检 WeKnora 开户", LogProvision: "执行 WeKnora 预开户", LogReconcile: "核对 WeKnora 预开户",
	})
	i18n.AppendLangMsg(i18n.En, map[i18n.MsgId]string{
		DirectoryAuth:        "The WeKnora credential is invalid or expired",
		DirectoryForbidden:   "The WeKnora credential lacks permission for this directory",
		DirectoryUnsupported: "This WeKnora version does not support the directory endpoint",
		DirectoryTooLarge:    "The WeKnora response exceeds the size limit",
		DirectoryFailure:     "Could not read the WeKnora directory. Check the service and network.",

		Invalid:               "Invalid WeKnora settings or request",
		Denied:                "You do not have access to this WeKnora instance or operation",
		Missing:               "The WeKnora record was not found",
		Changed:               "The WeKnora configuration changed or provisioning is running. Refresh to check the current state.",
		AdminKey:              "Could not verify the WeKnora administrator API key. Check its platform permissions, URL, and network.",
		Source:                "Could not verify the source Casdoor account, email, or application access",
		Disabled:              "The WeKnora instance or Langfuse configuration is disabled",
		Operation:             "This operation cannot run in its current state. Refresh the preview or review the existing provisioning record.",
		Session:               "Enter a valid WeKnora system administrator access token",
		KeyChange:             "Enter new credentials when changing the service URL",
		Evidence:              "Verify the Langfuse project connection, then record deployment and trace evidence",
		Policy:                "Explicitly save create_personal as the default workspace policy in WeKnora",
		OIDC:                  "The WeKnora OIDC authorization endpoint does not match the selected Casdoor application",
		Upstream:              "The WeKnora upstream check failed. Review permissions, settings, and connectivity.",
		Duplicate:             "This Mayfly host and management API address are already registered",
		NetworkPolicy:         "The Mayfly server network policy does not permit this management API address",
		APIUnsupported:        "This address did not return the required WeKnora management API. Check the version and reverse proxy.",
		AdminKeyRuntimeStage:  "reading the runtime queue",
		AdminKeyTenantsStage:  "querying the workspace directory",
		AdminKeyAuditStage:    "reading the platform audit log",
		AdminKeyMissingHeader: "WeKnora returned HTTP 401 while {{.stage}} because it received no authentication. Check that the reverse proxy forwards the X-API-Key header.",
		AdminKeyRejected:      "WeKnora returned HTTP 401 while {{.stage}} and rejected this key. Check that it was issued by this instance and has not expired or been revoked.",
		AdminKeyCapability:    "WeKnora returned HTTP 403 while {{.stage}}. Use a platform API key with {{.capability}} from System Settings. Workspace keys cannot call this endpoint.",
		AdminKeyConnection:    "Mayfly could not connect to WeKnora while {{.stage}}. Check the management API URL and connectivity from Mayfly.",
		AdminKeyRateLimit:     "WeKnora rate limited the request while {{.stage}}. Try again shortly.",
		AdminKeyContract:      "WeKnora did not return the expected management API response while {{.stage}}. Check the management API URL and reverse proxy.",
		AdminKeyUnavailable:   "WeKnora returned a server error while {{.stage}}. Check its service logs.",
		LogInstance:           "Save WeKnora instance settings", LogDelete: "Remove WeKnora instance registration", LogLangfuse: "Update WeKnora Langfuse settings",
		LogPrepare: "Preview WeKnora provisioning", LogProvision: "Provision WeKnora user", LogReconcile: "Reconcile WeKnora provisioning",
	})
}
