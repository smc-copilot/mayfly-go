# Mayfly-go 应用运维模块 PRD 与研发任务拆分 V1.0

> 文档版本：V1.0\
> 编制日期：2026-11-14\
> 源码基线：`smc-copilot/mayfly-go` / `feature/ver1.0`\
> 基线 Commit：`722ab5f58baf9c7014ed534927de6addd33713fe`\
> 指定基线应用版本：`v1.12.3`（实施时读取 app.go）\
> 文档性质：模块级 PRD、数据模型、接口规划和研发任务\
> 状态：研发规划稿；文中目标 API
> 和目标表均为新增设计，不代表当前分支已经实现

------------------------------------------------------------------------

# 0. 文档说明

## 0.1 目标

基于指定分支的现有代码，将 Mayfly Enterprise
的总体架构拆分为可独立开发、测试和验收的模块。

定位：Mayfly Enterprise 是集团智能体平台的资源、应用生命周期与治理控制台。Mayfly 管理资产、授权意图、策略版本、审批、下发和生效核对；Octop、Agent Gateway 等目标系统负责业务运行与实时执行，Mayfly 不进入员工每次业务请求的同步链路。Langfuse 是 Trace 观测真源，正文独立授权读取。

本文件覆盖：

1.  Application Registry。
2.  Application Instance Manager。
3.  Adapter SDK。
4.  Identity Provisioning。
5.  Group & Role Mapping。
6.  Operation Template Engine。
7.  Configuration Template Engine。
8.  Job Execution & State Reconciler。
9.  Application Maintenance。
10. Casdoor / Octop / WeKnora / NocoBase 适配计划。
11. 智能体资产、策略、质量、用量、公共资源及控制台可靠性治理，按第十四章 P6 分期。

## 0.2 研发基线

  项目       约束
  ---------- ----------------------------------------------
  仓库分支   `feature/ver1.0`
  Commit     `722ab5f58baf9c7014ed534927de6addd33713fe`
  后端       Go 1.27、Gin、GORM、IOC
  前端       Vue 3、TypeScript、Vite、Element Plus、Pinia
  后端分层   api → application → domain → infra
  前端请求   统一 `Api` 封装，禁止直接 axios
  前端文本   中英文 i18n
  数据迁移   遵循 `AGENTS.md` 的 Version / Migration 规则
  架构形态   模块化单体，不先拆微服务

## 0.3 研发状态标识

-   **Reuse**：直接复用当前分支已有能力。
-   **Extend**：在现有模块上扩展。
-   **New**：新增模块、实体、API 或页面。
-   **Verify**：必须先核实目标应用真实 API 或现场版本。
-   **External**：需要目标应用仓库同步开发。

------------------------------------------------------------------------

# 一、现有源码与新增模块映射

  ------------------------------------------------------------------------------------------------------------------
  规划模块          当前分支相关代码                             当前状态                 研发策略
  ----------------- -------------------------------------------- ------------------------ --------------------------
  Application       尚无通用应用产品目录                         缺失                     New
  Registry                                                                                

  Application       `internal/octop`                             仅 Octop 专用实例模型    Extend / Bridge
  Instance Manager                                                                        

  Adapter SDK       `internal/casdoor/domain/integration`        局部基础                 Extend，不能直接等同通用
                    有可选业务资源 Adapter Registry                                       App Adapter

  Identity          `internal/casdoor`                           无完整用户开通闭环       New / Extend
  Provisioning      目录同步；`internal/octop` 身份关联                                   

  Group & Role      `internal/sys`、`internal/tag` 有 Mayfly     不是集团外部用户组       New
  Mapping           自身角色和 Team                                                       

  Operation         `internal/flow`、`internal/machine`          无通用应用运维模板       New / Reuse
  Template Engine   有流程/脚本基础                                                       

  Configuration     各模块独立配置                               无统一多级模板           New
  Template Engine                                                                         

  Job Execution     `taskx`、`flow`、部分 AgentOps               有基础能力，缺通用应用   Extend
                                                                 Job 闭环                 

  State Reconciler  Casdoor 有目录同步状态                       无通用期望状态           New

  Application       `internal/octop`                             分散                     Extend
  Maintenance       有健康、采集、重启；其他资源模块有原生操作                            
  ------------------------------------------------------------------------------------------------------------------

## 1.1 必须先解决的重复模型

指定分支存在两套 Casdoor 目录连接模型：

-   `internal/casdoor`：服务级连接、管理凭证、组织发现、目录同步。
-   `internal/octop`：Octop 专用
    CasdoorConnection、应用快照、用户快照和身份关联。

本项目以 `internal/casdoor` 的服务级管理模型为主。`internal/octop`
保留业务关联和历史映射，逐步改为引用统一 Casdoor Service / Organization
/ Application。

不得在新模块中再创建第三套 Casdoor 连接表。

## 1.2 不复用的模型

-   `sys.Account` 是 Mayfly 运维平台登录用户，不是集团员工目录。
-   `sys.Role` 是 Mayfly 运维权限角色，不是 Octop / NocoBase
    的应用角色。
-   `tag.Team` 和 `TeamMember` 是 Mayfly 内部团队，不是集团业务用户组。
-   `t_casdoor_application` 是远端 Casdoor 应用快照，不是 Mayfly
    Application Definition。
-   `OctopInstance` 是 Octop
    专用实例模型，不应直接成为所有应用类型唯一通用实例表。

------------------------------------------------------------------------

# 二、模块总览与依赖关系

``` mermaid
flowchart TB
    REG["M1 Application Registry"]
    INS["M2 Application Instance Manager"]
    SDK["M3 Adapter SDK"]
    IAM["M4 Identity Provisioning"]
    GROUP["M5 Group & Role Mapping"]
    TPL["M6 Operation Template Engine"]
    CFG["M7 Configuration Template Engine"]
    JOB["M8 Job Execution / State Reconciler"]
    MAIN["M9 Application Maintenance"]

    REG --> INS
    REG --> SDK
    INS --> SDK
    SDK --> IAM
    JOB -->|"远端写入门禁 P1-J08"| IAM
    JOB -->|"远端写入门禁 P1-J08"| GROUP
    IAM --> GROUP
    SDK --> TPL
    TPL --> CFG
    JOB --> TPL
    JOB --> CFG
    JOB --> MAIN
```

建议依赖顺序：

P0 契约 → P1 Registry / Instance / 只读 Adapter → P1B 最小 Job 写入门禁 → P2 身份与首个受控写闭环 → P3 组和模板 → P4 复杂 Job / Reconcile / Maintenance → P5 应用扩展 → P6 智能体治理。P2 模型与 UI 可提前准备，远端写入必须通过 P1-J08。

------------------------------------------------------------------------

# 三、M1：Application Registry PRD

## 3.1 产品目标

建立集团应用产品目录，解决"一个应用类型对应多个运行实例、多个实例复用同一
Adapter 和模板"的问题。

``` text
Application Definition: octop
    ├── Octop-HR
    ├── Octop-CRM
    └── Octop-Finance
```

Application Registry 描述 Mayfly 中的应用产品类型，不是 Casdoor 的远端
OAuth Application。

## 3.2 用户与场景

  用户               使用场景
  ------------------ ------------------------------
  平台管理员         登记新的应用产品
  应用运维管理员     查看应用能力、版本和默认模板
  Adapter 开发人员   注册 Adapter 及兼容版本
  业务中心管理员     选择应用产品并创建实例

## 3.3 功能需求

### REG-FR-01 应用产品注册

字段：

-   `code`：唯一应用编码。
-   `name`：应用名称。
-   `category`：identity / agent / knowledge / business-ui / storage /
    infrastructure / other。
-   `vendor`：供应方。
-   `description`：说明。
-   `status`：draft / active / deprecated / disabled。
-   `homepage`：产品地址。
-   `docs_url`：运维文档。
-   `version_policy`：版本兼容策略。

### REG-FR-02 Adapter 绑定

应用可绑定默认 Adapter 和多个兼容版本：

-   adapter_code。
-   adapter_version。
-   supported_app_versions。
-   contract_version。
-   status。

### REG-FR-03 能力清单

能力 code 示例：

-   `connection.test`
-   `user.read`
-   `user.create`
-   `user.update`
-   `user.disable`
-   `group.read`
-   `group.create`
-   `group.membership`
-   `role.read`
-   `role.assign`
-   `config.read`
-   `config.apply`
-   `maintenance.health`
-   `maintenance.backup`
-   `maintenance.restore`
-   `maintenance.restart`
-   `maintenance.upgrade`

能力分别表达类型支持、实例验证与管理开关：

- 类型级 `support_status`：supported / unsupported / unknown，来自 Manifest 和版本契约。
- 实例级 `verification_status`：unverified / ready / forbidden / failed / stale，记录应用/Adapter 版本、凭据作用域 revision、最近验证、失效时间和证据。
- 管理级 `enabled`：是否允许在当前作用域执行。

有效能力同时满足类型支持、实例验证有效、主体及凭据有权限和开关启用。类型声明不能替代实例验证；只读凭据不能因 Adapter 支持写而获得写权限。

Action 名称采用规范注册表：Octop 预开通示例中，目标契约要求时 `user.ensure` 以 `user.preprovision_sso` 为前置；authorized-JIT、manual-import 和其他场景按注册契约及实例准入模式校验，`user.verify` 用于回读；原生 `user.create` 等能力经 Adapter 显式映射，不按字符串相似推导。

### REG-FR-04 默认模板绑定

应用可绑定用户初始化、用户组、配置、健康检查和维护模板。必须绑定具体模板版本，不使用
`latest` 作为生产执行版本。

## 3.4 目标数据模型

`app_definition`：

  字段              类型           约束
  ----------------- -------------- ----------------------------------
  id                uint64         主键
  code              varchar(64)    唯一
  name              varchar(128)   必填
  category          varchar(32)    必填
  vendor            varchar(128)   可空
  status            varchar(16)    draft/active/deprecated/disabled
  adapter_code      varchar(64)    默认 Adapter
  adapter_version   varchar(32)    版本
  description       text           可空
  docs_url          varchar(512)   可空

`app_capability`：

  字段              类型           说明
  ----------------- -------------- -------------
  app_code          varchar(64)    应用编码
  capability_code   varchar(128)   能力标识
  support_status    varchar(16)    类型级协议支持状态
  input_schema      text           输入 Schema
  output_schema     text           输出 Schema
  min_app_version   varchar(32)    最低版本
  max_app_version   varchar(32)    最高版本

`instance_capability` 保存实例、能力、应用及 Adapter 版本、凭据作用域 revision、verification_status、enabled、验证时间、有效期和证据；版本、配置或凭据作用域变化使验证失效。

## 3.5 目标 API

  Method   Path                                           说明
  -------- ---------------------------------------------- --------------
  GET      `/api/appops/applications`                     应用列表
  POST     `/api/appops/applications`                     注册应用
  GET      `/api/appops/applications/{id}`                应用详情
  PATCH    `/api/appops/applications/{id}`                更新应用
  GET      `/api/appops/applications/{id}/capabilities`   能力清单
  PUT      `/api/appops/applications/{id}/capabilities`   更新能力声明
  GET      `/api/appops/applications/{id}/templates`      默认模板绑定

以上为新增目标 API。

## 3.6 页面需求

``` text
应用中心
├── 应用产品目录
├── 应用产品详情
├── 应用能力
├── Adapter 绑定
└── 默认模板
```

列表展示应用名称、编码、类别、Adapter、兼容版本、能力数量、状态和实例数量。

## 3.7 研发任务

  Task      内容                                         交付
  --------- -------------------------------------------- -------------
  REG-001   Application Definition / Capability Entity   Entity
  REG-002   Repository 接口和 GORM 实现                  Persistence
  REG-003   Registry 用例服务                            Application
  REG-004   应用注册、查询、编辑 API                     API
  REG-005   应用产品目录前端                             Vue
  REG-006   Adapter 绑定和能力展示                       前后端
  REG-007   中英文 i18n                                  zh-cn / en
  REG-008   权限码和 Migration                           Migration
  REG-009   单元、API 和前端测试                         Test

## 3.8 验收标准

-   一个 `app_code` 只有一条有效定义。
-   一个 Application Definition 可对应多个实例。
-   能力必须显式声明。
-   unsupported 不能被当作 supported。
-   Casdoor 远端 Application 不得混入产品定义表。
-   停用应用定义不级联删除实例和历史 Job。

------------------------------------------------------------------------

# 四、M2：Application Instance Manager PRD

## 4.1 产品目标

建立通用应用实例登记、连接、资源依赖和状态管理。

## 4.2 当前代码复用

当前 `internal/octop` 已实现 Octop 专用实例。第一阶段不重写
OctopInstance，而是建立通用 Instance Manager，并为现有 OctopInstance
提供兼容映射。

## 4.3 功能需求

-   创建、编辑、停用实例。
-   关联 Application Definition。
-   关联业务中心。
-   关联 Machine / Database / Redis / Docker / File 等资源。
-   保存 API Endpoint。
-   保存认证方式和 Secret Reference。
-   读取 Adapter 能力。
-   测试连接。
-   查看实例健康。
-   查看版本和最近验证时间。
-   支持一个 Casdoor Application 关联多个 Octop 实例。

Application Definition、Casdoor Application 和部署实例独立标识并显式绑定。同一登录 Application 对应多实例时，由目标应用或 Gateway 验证实例作用域；登录成功不代表可访问所有实例。普通受权用户直接访问未授权实例必须被目标端拒绝。

## 4.4 目标数据模型

`app_instance`：

  字段                说明
  ------------------- -------------------------------------------------
  instance_code       全局唯一编码
  app_definition_id   应用产品定义
  center_id           业务中心
  name                实例名称
  environment         dev/test/staging/prod
  endpoint            管理 API 地址
  auth_type           none / bearer / oauth2 / basic / mTLS / custom
  credential_ref      Secret Reference
  app_version         目标应用版本
  status              draft / active / maintenance / disabled / error
  health_status       healthy / degraded / unhealthy / unknown

`app_instance_resource`：

-   instance_id
-   resource_id
-   relation_type
-   required
-   config_ref

## 4.5 目标 API

-   `GET/POST /api/appops/instances`
-   `GET/PATCH /api/appops/instances/{id}`
-   `POST /api/appops/instances/{id}/test`
-   `GET /api/appops/instances/{id}/capabilities`
-   `GET/PUT /api/appops/instances/{id}/resources`
-   `GET /api/appops/instances/{id}/health`

## 4.6 研发任务

  Task      内容
  --------- --------------------------------------
  INS-001   通用 Instance Entity / Repository
  INS-002   Resource Binding
  INS-003   OctopInstance 兼容读取适配
  INS-004   实例 CRUD API
  INS-005   连接测试和能力发现
  INS-006   实例详情和依赖资源 UI
  INS-007   实例健康状态聚合
  INS-008   旧 Octop 实例 ID 和 Casdoor 关联迁移
  INS-009   数据完整性和回归测试

## 4.7 验收标准

-   一个 Octop 产品可登记多个实例。
-   实例依赖资源不重复保存资源凭证。
-   删除应用定义不能级联删除实例和资源。
-   旧 Octop 页面和监控功能继续可用。
-   一个 Casdoor Application 可以关联多个 Octop 部署实例。

------------------------------------------------------------------------

# 五、M3：Adapter SDK PRD

## 5.1 产品目标

定义所有应用接入 Mayfly 的统一适配协议。

## 5.2 当前代码复用

`internal/casdoor/domain/integration` 和 `IntegrationRegistry`
已有可选业务资源 Adapter 的局部设计，但不是完整通用 Application Adapter
SDK。建议新增独立 App Adapter Registry。

## 5.3 接口拆分

不要要求所有应用实现一个巨大接口，按能力拆分：

``` go
type ConnectionAdapter interface {
    TestConnection(ctx context.Context, instance InstanceRef) error
}

type CapabilityAdapter interface {
    DiscoverCapabilities(ctx context.Context, instance InstanceRef) (Capabilities, error)
}

type UserAdapter interface {
    GetUser(ctx context.Context, instance InstanceRef, ref RemoteUserRef) (*RemoteUser, error)
    EnsureUser(ctx context.Context, instance InstanceRef, spec UserSpec) (*RemoteUser, error)
    DisableUser(ctx context.Context, instance InstanceRef, ref RemoteUserRef) error
}

type GroupAdapter interface {
    EnsureGroup(ctx context.Context, instance InstanceRef, spec GroupSpec) (*RemoteGroup, error)
    SyncGroupMembers(ctx context.Context, instance InstanceRef, spec GroupMembersSpec) error
}

type RoleAdapter interface {
    AssignRole(ctx context.Context, instance InstanceRef, spec RoleAssignment) error
}

type ConfigAdapter interface {
    GetConfig(ctx context.Context, instance InstanceRef, target ConfigTarget) (*ConfigSnapshot, error)
    ApplyConfig(ctx context.Context, instance InstanceRef, spec ConfigSpec) error
}
```

以上是目标契约，不是当前仓库接口。

## 5.3.1 Action 与统一结果契约

每个注册 Action 声明稳定 code、所需 capability、输入/输出 Schema、读写风险、幂等作用域、可重试条件、回读方法、异步查询和补偿前置条件。上述类型方法是目标端口示意，写操作还须接入统一 Executor 结果契约。

`OperationResult` 至少包含：

- execution_status：not_submitted / accepted / succeeded / failed / unknown。
- verification_status：not_checked / pending / verified / mismatch / unknown。
- remote_object_ref、remote_operation_id、目标 revision 和脱敏输出摘要。
- error_code、错误类别（拒绝、参数、冲突、暂时故障、未知结果）、回读线索。
- 重试建议及必要等待时间；是否重试由 Job 按 Action 契约决定。

远端已接受不等于业务已生效。提交结果未知先回读或人工核对，不能只返回普通 error 后统一重发。契约测试覆盖异步接受、提交后响应丢失与回读失败。

## 5.4 Adapter Manifest

至少包含：

-   Adapter ID / Version。
-   Supported Application Codes。
-   Supported Application Versions。
-   Authentication Types。
-   Capabilities。
-   JSON Schema。
-   Timeout / Retry Policy。
-   Secret References。
-   Health Check Definition。

## 5.5 执行上下文

每次 Adapter 操作必须由服务端构造：

-   actor_id
-   job_id
-   app_instance_id
-   credential_ref
-   idempotency_key
-   deadline
-   audit_context
-   requesting_subject、initiating_agent、approver_id、executor_service_id（适用时）
-   grant_ref/revision、plan_id/hash、policy_version、attempt_id、lease_token、目标前置 revision 和关联 request/run/trace ID

创建任务时授权不能代替执行前检查，服务端验证实例、Action 和凭据引用范围。前端不能覆盖执行人、目标实例、凭证引用和授权范围。

## 5.6 第一阶段实现策略

1.  编译期注册内置 Adapter。
2.  先实现 Casdoor 和 Octop Adapter。
3.  增加 Generic REST Adapter。
4.  后续增加受控 Script / S3 Adapter。
5.  暂不引入 Go `plugin` 动态加载。

## 5.7 研发任务

  Task      内容
  --------- -------------------------------------
  SDK-001   Adapter 接口拆分
  SDK-002   Manifest 和 Capability Schema
  SDK-003   Adapter Registry
  SDK-004   ExecutionContext 和 Secret Resolver
  SDK-005   统一错误类型和结果模型
  SDK-006   Adapter Contract Test Harness
  SDK-007   Generic REST Adapter
  SDK-008   Adapter 版本兼容检查
  SDK-009   Adapter 管理 UI

## 5.8 验收标准

-   Adapter 可以只实现自己支持的能力。
-   不支持的能力明确返回 unsupported。
-   Adapter 不接收前端明文 Secret。
-   目标实例、用户和组织身份由服务端验证。
-   所有 Adapter 通过契约测试。

------------------------------------------------------------------------

# 六、M4：Identity Provisioning PRD

## 6.1 产品目标

建立集团用户生命周期管理和跨应用用户初始化机制。

Mayfly 管理集团用户档案、用户授权意图和初始化任务；Casdoor
是统一身份认证来源；目标应用保留本地用户和内部角色。

## 6.1.1 字段真源与管理权

实施前按字段冻结责任矩阵：

| 数据 | 权威来源及职责 | 冲突处理 |
| --- | --- | --- |
| 工号、姓名、部门和在职状态 | 如接入 HR/员工目录，以其为准；未接入时明确唯一维护系统 | 不允许 Mayfly 与 Casdoor 双向无条件覆盖 |
| 认证 Subject、issuer、凭据和认证状态 | Casdoor 及明确绑定的身份提供方 | Mayfly 保存稳定引用和观测状态，不维护员工认证凭据 |
| 应用/资源授权意图 | Mayfly 管理的 Grant 和审批计划 | 保存来源、管理方、有效期及 revision |
| 目标账号、角色和会话实际状态 | 目标应用 | 回读差异，不把本地期望写成远端事实 |

`iam_user` 创建/编辑仅修改本系统有管理权的字段；外部主数据只读或通过指定源系统变更。同步保存来源标识、源 revision、时间和完整性；读取失败或分页不完整不能推导删除。

人工接管、身份合并、迁移和外部变更冲突保留证据，差异进入待核对，不默认自动覆盖。

## 6.2 功能需求

-   创建集团用户档案。
-   关联 Casdoor 身份。
-   更新用户基本资料。
-   启用 / 禁用。
-   用户组成员关系。
-   分配应用实例授权。
-   查看目标应用本地用户映射。
-   初始化、重试和状态核对。
-   离职回收和审计。

## 6.3 目标数据模型

`iam_user`：

-   id
-   user_code
-   employee_no
-   username
-   display_name
-   email
-   mobile
-   department_code
-   status
-   source_system
-   created_at
-   updated_at

`iam_external_identity`：

-   id
-   user_id
-   provider_code
-   issuer
-   subject
-   source_id
-   source_owner
-   source_name
-   status
-   last_verified_at

`app_user_binding`：

-   id
-   user_id
-   app_instance_id
-   remote_user_id
-   remote_username
-   remote_role
-   status
-   provision_job_id
-   last_verified_at
-   last_error_code

唯一键应基于稳定 Subject / Source
ID，不使用邮箱、用户名和显示名跨组织自动合并。

`app_access_grant` 独立于账号绑定：grant_id、主体类型及 ID、应用/实例/资源目标与作用域、允许动作、来源、managed_by、policy_version、revision、有效期、状态、撤销原因、审批引用、目标端授权引用与验证证据。状态为 pending_approval / active / expired / revoked；账号存在或门户可见不代表访问权。

组织归属、应用准入、资源共享分开建模。公共知识库、公共智能体、公共 Business UI Plugin 和公共单据按跨组织、跨应用公共授权使用，保留真实身份；公共使用与内容管理分别授权，受限知识按真实授权控制。

## 6.4 Casdoor 特殊约束

-   `internal/casdoor` 是唯一 Casdoor Service 入口。
-   管理 Client Credentials 应用与普通员工身份分离。
-   `built-in` 原生保护不能自动关闭。
-   用户目标组织由身份策略配置，不写死在 Service 连接字段。
-   保留真实组织归属，不以 `twenty` 作集团默认值；明确采用统一归属策略时须另行评审并保留原身份及迁移记录。
-   用户创建必须先验证目标组织和激活/外部认证路径。
-   当前现场版本的用户创建能力仍需核实，未验证前不开放自动创建。

## 6.5 Octop 特殊约束

当前 Mayfly `internal/octop`
能读取远程业务用户并维护人工身份关联，但没有完整的用户创建和权限配置闭环。

Octop 项目需要同步新增目标管理 API：

  Method   Path                                           用途
  -------- ---------------------------------------------- -----------------
  POST     `/api/admin/provisioning/users`                预创建 SSO 用户
  PATCH    `/api/admin/provisioning/users/{id}`           更新用户资料
  PUT      `/api/admin/provisioning/users/{id}/policy`    角色和权限配置
  POST     `/api/admin/provisioning/users/{id}/disable`   禁用
  POST     `/api/admin/provisioning/users/{id}/enable`    恢复
  GET      `/api/admin/provisioning/users/{id}`           回读验证

要求：

-   Mayfly 使用独立服务端凭据。
-   Subject 必须验证 issuer。
-   同一用户重复请求幂等。
-   SSO 用户不要求本地密码。
-   按实例配置 preprovision-only / authorized-JIT / manual-import，仅开放已验证获批准的模式；禁止无授权 JIT。存量合法用户经人工核验及稳定 Subject 绑定接管，不能因缺少映射批量禁用。
-   禁用/回收核对本地访问、会话、API Key 和服务凭据，无法即时撤销时显示残余窗口及人工处置。
-   角色和权限不能由普通用户 API 任意提升。

## 6.6 初始化状态

初始化与业务生命周期分别建模：

- 用户生命周期：active / suspended / departed，由明确主数据与认证策略驱动。
- Grant 生命周期：pending_approval / active / expired / revoked。
- 每实例开通：not_started / pending / running，结果为 succeeded / partial_failed / failed / unknown；重试新增 attempt 并保留原结果。
- 账号绑定实际状态：active / disabled / revoked / unknown，以回读为准。
- 验证状态：not_checked / pending / verified / mismatch / unknown。

每个应用独立保存结果；执行成功但未回读不能显示访问已生效。部分成功保留成功步骤，失败和 UNKNOWN 单独核对。所有开通/撤销写操作依赖 M8 最小 Job，在 P1B 门禁通过后执行。

## 6.7 研发任务

  Task      内容
  --------- ------------------------------------------
  IAM-001   集团用户实体和仓储
  IAM-002   外部身份映射
  IAM-003   用户 CRUD API
  IAM-004   Casdoor Service / Organization 统一引用
  IAM-005   Casdoor 用户写能力契约测试
  IAM-006   Casdoor 用户创建/更新/禁用（验证后启用）
  IAM-007   Octop Provisioning API（Octop 仓库）
  IAM-008   Octop Adapter
  IAM-009   用户初始化 Job
  IAM-010   用户绑定和状态页面
  IAM-011   禁用、恢复和离职回收
  IAM-012   幂等、重复请求和部分失败测试

## 6.8 验收标准

-   一个集团用户在 Casdoor 只存在一份身份。
-   同一用户可映射多个 Octop 实例本地账号。
-   重复初始化不重复创建。
-   不使用邮箱或姓名自动合并账号。
-   Octop 用户必须绑定稳定外部身份。
-   目标应用初始化失败时可单独重试。
-   禁用后真实访问被阻断，而不只是隐藏门户入口。

------------------------------------------------------------------------

# 七、M5：Group & Role Mapping PRD

## 7.1 产品目标

统一管理集团用户组，并映射到目标应用支持的 Group、Role 或 Permission。

## 7.2 功能需求

-   创建、编辑、停用集团用户组。
-   添加 / 移除成员。
-   绑定一个或多个应用实例。
-   配置集团组到远端 Group 的映射。
-   配置集团组到远端 Role 的映射。
-   执行成员同步。
-   比较期望成员和实际成员。
-   只撤销由 Mayfly 管理的成员关系。

组关系使用 managed_by、source_ref、remote_relation_ref 标识；保留外部成员和角色，不整组覆盖未接管关系。撤销前计算直接、其他组及公共授权的剩余有效依据，仅撤销本系统管理且无有效依据的关系。

## 7.3 目标数据模型

-   `iam_group`：集团用户组。
-   `iam_group_member`：成员关系。
-   `app_group_binding`：远端用户组映射。
-   `app_role_mapping`：角色映射。

## 7.4 研发任务

  Task      内容
  --------- --------------------
  GRP-001   Group Entity
  GRP-002   成员管理
  GRP-003   App Group Binding
  GRP-004   Role Mapping
  GRP-005   Group Sync Job
  GRP-006   Group 差异页面
  GRP-007   成员增删和撤销测试

## 7.5 验收标准

-   一个集团组可映射多个应用实例。
-   不支持原生 Group 的应用可以映射 Role。
-   移除集团成员只撤销 Mayfly 管理的授权。
-   外部创建的 Group / Role 不得被误删。
-   用户组同步支持幂等和部分失败。

------------------------------------------------------------------------

# 八、M6：Operation Template Engine PRD

## 8.1 产品目标

把应用初始化和维护操作从固定脚本变成可版本化、可复用的声明式模板。

## 8.2 模板类型

  类型            示例
  --------------- ----------------------
  Provision       用户初始化
  Identity        用户组和角色配置
  Configuration   Octop 默认配置
  Maintenance     健康检查、备份、重启
  Lifecycle       启用、禁用、下线

## 8.3 模板示例

``` yaml
apiVersion: mayfly.io/v1
kind: OperationTemplate

metadata:
  code: octop-user-provision
  version: 1.0.0
  app: octop

spec:
  parameters:
    user:
      type: object
      required: true
    role:
      type: string
      required: true

  preconditions:
    - capability: user.preprovision_sso
      required: true

  steps:
    - id: ensure-user
      action: user.ensure
      input:
        user: "${params.user}"

    - id: assign-role
      action: role.assign
      depends_on:
        - ensure-user
      input:
        role: "${params.role}"

    - id: verify
      action: user.verify
      depends_on:
        - assign-role

  failure:
    retry:
      max_attempts: 2
      strategy: exponential
    on_unknown: reconcile
```

模板只能调用已注册 Adapter Action，不允许模板执行任意 Go 代码。

## 8.4 功能需求

-   模板创建、编辑和发布。
-   模板版本不可变，发布版本固定 Action、参数 Schema 和能力映射；Job 固定模板、Adapter、策略版本及参数摘要，审批绑定不可变计划。
-   参数 Schema。
-   默认值和必填校验。
-   变量引用。
-   前置条件。
-   步骤依赖。
-   审批策略。
-   失败策略。
-   补偿动作。
-   执行预览。
-   模板绑定实例。

## 8.5 研发任务

  Task      内容
  --------- -----------------------
  TPL-001   模板实体和版本模型
  TPL-002   YAML/JSON Schema 校验
  TPL-003   模板变量解析
  TPL-004   步骤依赖解析
  TPL-005   前置能力检查
  TPL-006   模板预览
  TPL-007   模板版本发布
  TPL-008   模板列表和编辑页面
  TPL-009   模板测试用例

## 8.6 验收标准

-   已发布版本不可覆盖。
-   模板只能调用注册的 Adapter Action。
-   unsupported Action 无法绕过。
-   参数在执行前校验。
-   旧 Job 可以引用原模板版本复现。

------------------------------------------------------------------------

# 九、M7：Configuration Template Engine PRD

## 9.1 产品目标

统一管理应用实例、用户组和用户配置。

## 9.2 配置作用域

``` text
集团默认配置
  -> 应用产品默认配置
     -> 应用实例配置
        -> 用户组配置
           -> 用户个性化配置
```

## 9.3 功能需求

-   配置模板创建和版本。
-   参数类型和 Schema。
-   默认值。
-   Secret Reference。
-   多级配置合并。
-   protected_fields。
-   配置预览和差异。
-   配置下发。
-   配置回读。
-   配置回滚。

## 9.3.1 合并与冲突规则

- 默认配置与强制策略分别保存；默认值可按授权覆盖，强制限制不能被低层作用域放宽。
- 用户属于多个组时使用显式、可审计优先级；同优先级冲突拒绝并解释，不能按查询顺序决定。
- Schema 明确标量覆盖、对象逐字段合并、集合按稳定键合并或整体替换；显式删除区分未提供和空值。
- 角色、工具、模型与预算按各自策略计算，不能用通用集合并集扩大授权。
- Preview 展示每项来源、覆盖链、强制限制和冲突；缺少目标端执行/回读能力的字段不开放下发。
- 以下 token_quota 为能力示例，仅在执行端能强制执行且可回读时启用，不表示当前 Octop 已支持。

## 9.4 示例

``` yaml
apiVersion: mayfly.io/v1
kind: ConfigurationTemplate

metadata:
  code: octop-user-default
  version: 1.0.0
  app: octop

spec:
  scope: user

  defaults:
    locale: zh
    enabled: true
    token_quota: 50000

  protected_fields:
    - role
    - permissions
    - enabled

  apply:
    strategy: merge
    verify_after_apply: true
```

## 9.5 目标数据模型

-   `config_template`
-   `config_template_version`
-   `config_binding`
-   `config_parameter`
-   `config_snapshot`
-   `config_diff`

## 9.6 研发任务

  Task      内容
  --------- --------------------
  CFG-001   配置模板数据模型
  CFG-002   Schema 和类型验证
  CFG-003   配置继承与合并
  CFG-004   Secret Reference
  CFG-005   protected_fields
  CFG-006   Diff / Preview
  CFG-007   Apply / Verify
  CFG-008   配置模板 UI
  CFG-009   配置冲突和回滚测试

## 9.7 验收标准

-   不同实例复用同一模板但使用不同参数。
-   Secret 不进入模板明文、前端和日志。
-   低级作用域不能覆盖受保护字段。
-   应用配置写入后必须回读验证。
-   配置失败保留旧快照和错误原因。

------------------------------------------------------------------------

# 十、M8：Job Execution & State Reconciler PRD

## 10.1 产品目标

所有用户初始化、模板应用、配置同步和应用维护操作统一进入任务中心。

首个远端写入前完成 P1B 最小 Job；使用版本固定的服务端操作定义，不依赖完整模板编辑器。P4 扩展复杂 DAG 和通用 Reconciler。

## 10.2 状态与恢复操作分离

审批状态：not_required / pending / approved / rejected / expired。

Job/Step 执行状态：

``` text
CREATED -> PREVIEWED -> WAITING_APPROVAL -> READY -> RUNNING
RUNNING -> SUCCEEDED | PARTIAL_FAILED | FAILED | UNKNOWN | CANCELED
PREVIEWED / WAITING_APPROVAL / READY -> EXPIRED | CANCELED
```

无须审批的只读或策略明确允许操作可从 PREVIEWED 到 READY，有副作用操作仍执行相应审批及授权要求。SUCCEEDED 表示该次执行完成，业务生效另由验证状态表示。

验证状态：not_checked / pending / verified / mismatch / unknown。

RETRY、RECONCILE、COMPENSATE 是恢复操作或子 Job 类型，不作为必经状态。重试新增 attempt，保留历史请求与证据；UNKNOWN 通过有记录的核对收敛，无法确定时保留并转人工处理。

## 10.3 不可变 Preview 与审批计划

`operation_plan` 固定以下内容，并计算服务端 plan_hash：

- 目标应用、实例、远端对象及作用域。
- Action、模板/Adapter 固定版本、参数 Schema 与脱敏参数摘要。
- policy_version、Grant 引用/revision、必要前置状态 revision。
- 申请人、发起 Agent、代理关系、风险、审批策略及有效期。
- 凭据引用及所需能力范围，不包含明文；执行时重新授权解析。

执行所需的非凭据参数保存在受限、版本不可变的参数对象中，计划摘要覆盖其真实内容；展示与审计只输出脱敏副本。执行器仅解析该计划绑定的参数版本，不能使用审批后的可变表单值。凭据始终通过服务端授权引用解析。

审批绑定 plan_id / plan_hash。执行前重验主体、授权、目标、版本和有效期；目标或参数变化重新生成计划。前置状态、策略、权限变化导致原条件不满足时，停止并重新预览/审批。

## 10.4 持久执行、恢复与补偿

- Job/Step/attempt、计划与审批关系持久化；入队和状态更新不能留下无人领取的已提交任务。按数据库能力选择事务任务表或 outbox，并验证提交后崩溃恢复。
- Worker 保存 owner、lease_token、lease_expires_at 和心跳；过期执行者不得覆盖新领取者结果。目标端不支持防重复时，接管先回读，不能假定旧远端动作已停止。
- 幂等键限定目标与动作，同键同参复用结果、同键异参拒绝；本地幂等不构成远端 exactly-once 保证。
- 冲突锁按实例与远端对象/动作冲突域定义；恢复/升级可锁实例，独立账号操作按契约细分。
- Executor 消费统一 OperationResult；已提交但响应丢失进入 UNKNOWN，按远端操作 ID 或稳定对象身份查询，不盲目重发。
- 重试仅针对允许的错误；拒绝、参数错误和冲突不默认重试。超时、最大次数和退避有上限。
- 取消停止后续派发，不宣称已接受的远端动作必然被撤回；继续回读事实。
- 补偿依赖 Action 声明与当前前置状态，保护原有账号、外部成员和共享资源。不可逆或无法核对的动作进入人工处理，不承诺通用自动回滚。
- 多应用部分成功保留成功结果，失败目标独立恢复；UNKNOWN 不触发未经核对的逆向删除。

## 10.5 目标数据模型

- `operation_plan`：plan_id/hash、目标、固定版本、受限不可变参数对象引用与摘要、脱敏展示、前置 revision、Grant/审批策略及 expires_at。
- `operation_job`：job_id/type、plan_id、actor_id、requesting_subject、initiating_agent、executor_service_id、关联 request/run/trace ID、审批/执行/验证状态、idempotency_key 和起止时间。
- `operation_job_step`：job_id、step_code、依赖、adapter_code/version、action_code、脱敏输入/输出摘要、远端对象/操作引用和错误类别。
- `operation_attempt`：attempt_id、step_id、attempt_no、lease_token、owner、lease_expires_at、心跳、提交/回读证据与起止时间。
- `desired_state_snapshot`：target_type/id、state_version、policy_version、管理字段、脱敏状态及 checksum。
- `observed_state_snapshot`：target_type/id、远端 revision、observed_at、完整性、脱敏状态、checksum 和证据引用。

## 10.5.1 Desired / Observed 与漂移治理

分别记录期望版本、已下发版本和目标端确认版本；读取失败或过期标记 unknown/stale，不能直接当作漂移。

只比较 Mayfly 管理的字段；外部人工变更、外部管理字段及保护字段分别处理。修复先生成差异和新计划，经授权审批后执行。持续失败暂停并告警，设置重试上限、节流和作用域急停，避免反复覆盖源端。

## 10.5.2 现有 AgentOps 与外部执行器衔接

Mayfly 运维 Agent、外部执行器在明确授权范围内提出计划，通过统一 Job/审批链执行写动作。复用现有一次性工具许可、参数锁定原则，不能仅凭 Agent 自述或提示词授权。

Octop 业务 Run、Mayfly AgentOps Run 与 operation_job 分域，以关联 ID 贯通审计。中央业务任务调度不属于该 Job 引擎的默认职责，另行定义后才接入。

## 10.6 研发任务

| Task | 内容 | 阶段 |
| --- | --- | --- |
| JOB-001 | Job / Step / Attempt / Plan 模型 | P1B |
| JOB-002 | 持久领取、提交与恢复 | P1B |
| JOB-003 | 审批/执行/验证状态 | P1B |
| JOB-004 | 幂等、租约与冲突锁 | P1B |
| JOB-005 | 最小 Executor 与统一结果 | P1B |
| JOB-006 | 超时、取消与受限重试 | P1B，P4 扩展 |
| JOB-007 | UNKNOWN 回读与人工核对 | P1B，P4 扩展 |
| JOB-008 | 固定计划审批和执行前重验 | P1B |
| JOB-009 | 状态与步骤证据 UI | P1B，P4 扩展 |
| JOB-010 | 汇总报告与复杂恢复 | P4 |
| STATE-001 | Desired / Observed State | P4 |
| STATE-002 | 管理字段差异和冲突 | P4 |
| STATE-003 | 漂移检测、节流与暂停 | P4 |
| STATE-004 | 审批后修复及回读 | P4 |

桥接计划：在 `server/internal/agentops/application/proposal_gateway.go`、`proposal_exec.go` 和 `run_service.go` 评估将获授权提案转为固定 Plan/Job；AgentOps Run 与业务 Run 保留独立生命周期，只用关联 ID 关联，不能直接作为 Job。评估 `server/internal/flow/application/procinst_biz.go`、`procinst_task.go` 的审批回调与 plan_id/hash 绑定；队列仅负责唤醒，持久 Job 表及租约是领取真源，审批与队列能力须先做契约验证。以上为建议落点，不表示已实现或允许绕过 Job。

## 10.7 验收标准

-   相同幂等键重复提交不重复创建。
-   多应用部分成功不丢失已成功状态。
-   远端超时不会直接盲目重试。
-   满足 Action 重试契约且结果已核对的失败步骤可单独重试。
-   Job 可追溯操作者、模板版本、参数、目标和结果。
-   漂移修复前必须生成差异并审批。


- 审批后改目标、参数、版本或排队期间撤权必须使计划失效；提交响应丢失、Worker 崩溃和过期租约需故障注入验证。
- 执行成功与业务生效分别展示，UNKNOWN 回读或人工核对；补偿保护存量账号、外部关系及公共资源。

------------------------------------------------------------------------

# 十一、M9：Application Maintenance PRD

## 11.1 产品目标

在统一 Adapter 和 Job
基础上，实现应用健康、备份、恢复、重启、升级和下线维护。

## 11.2 功能分期

  能力           优先级   说明
  -------------- -------- ------------------------------
  HealthCheck    P1       第一阶段
  ConfigCheck    P1       第一阶段
  Backup         P2       复用数据库/文件能力
  Restore        P2       高风险审批
  Restart        P2       目标应用支持时开放
  Upgrade        P3       调用应用发布控制器
  Decommission   P3       撤销授权、保留数据、释放资源

## 11.3 研发任务

  Task      内容
  --------- ------------------------------
  MNT-001   Maintenance Adapter 能力定义
  MNT-002   HealthCheck Template
  MNT-003   Backup Template
  MNT-004   Restore Template
  MNT-005   Restart Template
  MNT-006   Upgrade Controller Adapter
  MNT-007   Decommission Workflow
  MNT-008   维护页面和审批
  MNT-009   恢复演练和审计测试

------------------------------------------------------------------------

# 十二、首批 Adapter 研发规格

## 12.1 Casdoor Adapter

### 当前可复用能力

-   Service / ManagementCredential。
-   Client Credentials。
-   组织发现。
-   应用和用户目录读取。
-   角色、群组、权限投影。
-   目录同步状态。
-   ManagementClient 中部分已验证的读取和更新协议。

### 需要补齐

-   以 ServiceManager 作为唯一服务入口。
-   远端用户创建/激活路径验证。
-   用户禁用/恢复协议验证。
-   应用访问授权完整语义。
-   Preview / Apply / ReadBack API。
-   远端对象身份校验。
-   角色、用户组成员和权限管理契约。
-   旧 `internal/octop` CasdoorConnection 兼容迁移。

### 不得实现

-   普通员工使用管理 Client Secret。
-   将普通业务应用凭证当作全局管理凭证。
-   关闭 Casdoor 原生内置组织保护。
-   每个 Octop 实例重复建立一套 Casdoor 服务连接。

## 12.2 Octop Adapter

### 可复用能力

-   Octop 实例登记和监控。
-   Octop HTTP API 检查。
-   远程业务用户只读读取。
-   Casdoor 用户与 Octop 用户人工身份关联。

### 需要 Octop 仓库同步开发

-   SSO User Preprovision API。
-   外部 Subject 绑定。
-   禁止未经授权的 JIT 自动注册。
-   用户角色和权限更新 API。
-   用户禁用/恢复 API。
-   服务端管理凭据认证。
-   幂等和回读验证。

第一阶段仅开放真实契约验证通过的实例能力；类型未知为 unknown、实例未验证为 unverified，确认不支持为 unsupported，均不开放执行。

## 12.3 WeKnora Adapter

先核对目标部署版本 API：

-   用户管理。
-   知识库 / 知识空间。
-   用户访问授权。
-   文件和知识库关联。
-   访问状态回读。

未确认前不预设 API 路径，也不承诺原生用户组能力。

## 12.4 NocoBase Adapter

先确认集团实际使用的 NocoBase 版本、授权版本和插件接口：

-   用户。
-   角色。
-   ACL。
-   DataSource。
-   应用插件。
-   配置和维护。

集团统一部署一套 NocoBase，不意味着每个业务中心都重复部署 NocoBase。

------------------------------------------------------------------------

# 十三、前端菜单和页面任务

目标菜单：

``` text
应用运维中心
├── 运维总览
├── 应用中心
│   ├── 应用产品目录
│   ├── 应用实例
│   ├── 实例依赖
│   └── 健康状态
├── 用户与组织
│   ├── 集团用户
│   ├── 用户组
│   ├── 用户组成员
│   ├── 应用授权
│   └── 应用账号映射
├── Adapter 中心
│   ├── Adapter 清单
│   ├── 能力清单
│   └── 契约测试
├── 模板中心
│   ├── 用户初始化模板
│   ├── 用户组模板
│   ├── 配置模板
│   └── 维护模板
├── 配置中心
│   ├── 应用默认配置
│   ├── 实例配置
│   ├── 用户组配置
│   ├── 用户配置
│   └── 配置差异
├── 任务中心
│   ├── 初始化任务
│   ├── 配置任务
│   ├── 维护任务
│   ├── 失败任务
│   └── 审批记录
└── 应用维护
    ├── 健康巡检
    ├── 备份恢复
    ├── 重启升级
    └── 配置漂移
```

  Task     页面
  -------- ------------------------------------
  UI-001   Application Catalog
  UI-002   Application Detail / Capability
  UI-003   Application Instance List / Detail
  UI-004   Group & User Management
  UI-005   User App Bindings
  UI-006   Adapter Registry
  UI-007   Template List / Editor
  UI-008   Config Template / Diff
  UI-009   Job List / Detail / Progress
  UI-010   Maintenance Dashboard

前端全部使用统一 API 封装和 i18n，按现有组件规范开发。

------------------------------------------------------------------------

# 十四、统一研发任务清单与依赖

## 14.1 P0：基线与设计冻结

  ID      任务                                     依赖    产出
  ------- ---------------------------------------- ------- ---------------------
  P0-01   核对指定分支 Commit 和工作区基线         无      基线记录
  P0-02   核对 Casdoor 双模型                      无      迁移方案
  P0-03   定义 Application / Instance / Resource   无      数据模型
  P0-04   定义 IAM User / Group / Grant            无      身份模型
  P0-05   定义 Adapter SDK 契约                    P0-03   SDK Spec
  P0-06   定义 Template / Job 契约                 P0-05   Template / Job Spec
  P0-07   确认 Migration 批次策略                  无      Migration Plan
  P0-08   字段真源、Grant、实例及公共资源授权      P0-04   责任矩阵与授权契约
  P0-09   固定计划、结果与租约恢复契约             P0-06   执行契约
  P0-10   数据分级与运行时治理责任                 P0-05   治理边界

## 14.2 P1：Registry / Instance / Adapter

  ID      任务                                       依赖    产出
  ------- ------------------------------------------ ------- --------
  P1-01   Application Registry Entity / Repository   P0-03   后端
  P1-02   Application Registry API                   P1-01   API
  P1-03   Application Catalog UI                     P1-02   页面
  P1-04   Adapter Manifest / Registry                P0-05   后端
  P1-05   能力只读发现与实例验证                   P1-04   API
  P1-06   Generic Instance Entity / Binding          P1-01   后端
  P1-07   OctopInstance 兼容读取适配                 P1-06   兼容层
  P1-08   Instance UI / Health                       P1-06   页面

## 14.3 P1B：最小 Job 内核（远端写入前置门禁）

| ID | 任务 | 依赖 | 产出 |
| --- | --- | --- | --- |
| P1-J01 | Job / Step / Attempt / Plan 持久化 | P0-09 | 模型与仓储 |
| P1-J02 | Action 与统一 OperationResult | P1-04、P1-J01 | 最小 Executor |
| P1-J03 | 幂等、持久领取、租约、心跳及锁 | P1-J02 | 执行保护 |
| P1-J04 | 固定 Preview、审批及执行前重验 | P0-08、P1-J02 | 受控计划 |
| P1-J05 | 超时、受限重试、UNKNOWN 与崩溃恢复 | P1-J03 | 恢复机制 |
| P1-J06 | 脱敏审计、状态及步骤详情 | P0-10、P1-J04 | 最小 UI |
| P1-J07 | 重复请求、失效计划、撤权及故障注入 | P1-J04、P1-J05、P1-J06 | 验收证据 |
| P1-J08 | 首个写场景准入门禁 | P1-J07、目标 Action 真实契约 | 可接入业务写 Job |

P1B 可与 P1 只读工作在契约冻结后协同推进；P2 数据模型和 UI 可以准备，任何远端用户、组、授权和配置写入均须通过 P1-J08。

## 14.4 P2：Casdoor / Identity

  ID      任务                             依赖           产出
  ------- -------------------------------- -------------- ----------
  P2-01   Casdoor Service 统一引用         P0-02          领域映射
  P2-02   Casdoor Adapter                  P1-04          Adapter
  P2-03   Casdoor 远端用户写能力契约测试   P2-02          测试报告
  P2-04   IAM User / External Identity     P0-04、P0-08   后端
  P2-05   用户授权与绑定模型               P2-04          后端
  P2-06   Octop Provisioning API           Octop 仓库     外部接口
  P2-07   Octop Adapter Provisioning       P1-04、P2-06   Adapter
  P2-08   用户初始化 Job                   P2-03、P2-05、P2-07、P1-J08   首个受控写闭环
  P2-09   用户管理 UI                      P2-04          页面
  P2-10   用户禁用和回收                   P2-08          业务闭环
  P2-11   其他已验证授权场景首个闭环       P2-05、P1-J08、目标真实契约   备选写闭环

## 14.5 P3：Group / Template / Config

  ID      任务                         依赖    产出
  ------- ---------------------------- ------- --------
  P3-01   IAM Group / Member           P2-04   后端
  P3-02   Group / Role Mapping         P3-01   后端
  P3-03   Operation Template Version   P0-06   后端
  P3-04   Template Parameter Schema    P3-03   校验器
  P3-05   Configuration Template       P3-03   后端
  P3-06   Config Merge / Diff          P3-05   服务
  P3-07   Template Preview             P3-03、P1-J04   API
  P3-08   Template Editor UI           P3-03   页面
  P3-09   Group Sync Job               P3-02、P1-J08   Job

## 14.6 P4：Job / Reconcile / Maintenance

  ID      任务                                 依赖    产出
  ------- ------------------------------------ ------- ----------
  P4-01   扩展计划/步骤 DAG 与报告模型         P1-J01、P3-03   后端
  P4-02   模板 Executor 与复杂依赖执行          P4-01、P1-J08   执行器扩展
  P4-03   跨对象冲突域和并发调优                P4-02、P1-J03   保护扩展
  P4-04   条件补偿与复杂恢复                    P4-02、P1-J05   恢复扩展
  P4-05   复杂审批与计划失效处理                P4-02、P1-J04   审批扩展
  P4-06   任务聚合与执行报告                    P4-01、P1-J06   页面扩展
  P4-07   Desired / Observed State             P4-02   状态模型
  P4-08   Drift Detection                      P4-07   漂移服务
  P4-09   Health / Backup / Restart Template   P4-02   模板
  P4-10   Maintenance UI                       P4-09   页面

## 14.7 P5：应用扩展

  ID      任务                        依赖       产出
  ------- --------------------------- ---------- ----------
  P5-01   WeKnora Adapter             SDK 稳定   Adapter
  P5-02   NocoBase Adapter            SDK 稳定   Adapter
  P5-03   S3 / MinIO Adapter          SDK 稳定   Adapter
  P5-04   Generic REST Adapter        SDK 稳定   Adapter
  P5-05   Controlled Script Adapter   安全评审   Adapter
  P5-06   Adapter 兼容性管理          P1-04      管理能力
  P5-07   Adapter Contract Test CI    P1-04      CI

------------------------------------------------------------------------

## 14.8 P6：智能体治理扩展（按需分片）

| ID | 任务 | 依赖 | 产出 |
| --- | --- | --- | --- |
| GOV-001 | 资产元数据、版本和依赖 | P1-06、源端读取契约 | 资产目录 |
| GOV-002 | 资产发布、影响分析与批准回退 | GOV-001、P3-03、P1-J08、源端写/回读契约 | 发布证据 |
| GOV-003 | 模型/工具/代理授权策略 | P0-08、Runtime/Gateway 契约 | 版本策略 |
| GOV-004 | 下发、目标回读与漂移 | GOV-003、P1-J08、P4-07、目标端写/回读契约 | 生效矩阵 |
| GOV-005 | Langfuse 会话/Run/Job 关联与质量 | 现有 Trace、P1-07 | 可追溯指标 |
| GOV-006 | 用量归属、预算与告警 | GOV-005、计量契约 | 用量视图 |
| GOV-007 | 执行端配额与限额验证 | GOV-006、P1-J08、执行端写/回读契约 | 生效证据 |
| GOV-008 | 公共资源范围与知识治理 | P0-08、源端授权 | 资源治理 |
| GOV-009 | 运维 Agent/外部执行器受控接入 | P1-J08、代理授权、目标端写/回读契约 | 关联审计 |
| GOV-010 | 控制台、Job 与凭据恢复演练 | P1B、部署方案 | 演练证据 |

上述为目标任务，职责及验收见 14.9、14.10 及第十六章，不代表当前分支已交付。GOV-003 仅定义并管理策略版本；任何策略发布、资产变更、外部执行器或配额的远端写入均依赖 P1-J08、目标端执行与回读契约及授权，协议未验证时保持关闭。

------------------------------------------------------------------------

## 14.9 智能体治理与可靠性需求

### 14.9.1 资产与发布治理

登记专家定义与部署、Prompt 版本、技能包、MCP 工具、连接器、知识源和 Business UI Plugin 的元数据：稳定源标识、所属系统、维护人、共享范围、版本、依赖、审批及发布状态。

源内容和业务事实继续保存在原系统。Mayfly 提供引用、管理证据和影响分析，回答谁维护、谁可使用、哪些实例/专家依赖。发布固定依赖版本；安装、回退和删除只在源端支持且可回读时开放。可见资产不自动代表有发布管理权。

### 14.9.2 模型、工具与代理授权策略

策略覆盖模型准入、工具读写风险、数据外发范围、人工确认、服务身份、代理授权和急停。Mayfly 管版本、审批、发布与核对，Runtime/Gateway 在实际调用时强制执行。

分发记录 desired_version、dispatched_version、observed_version、目标范围、时间、验证和错误证据；部分失败不能标全量生效，版本冲突与过期结论进入待核对。

员工、业务 Agent、Mayfly 运维 Agent 和外部执行器分别识别。代理权限由服务端校验，不能用管理凭据或 Agent 自述扩权；提案、审批、执行、复核保留不同主体身份链。

### 14.9.3 运行质量与可观测性

复用 Octop 用户/专家/会话与 Langfuse Trace/Observation 查询，关联业务 request/run/trace、实例、用户、专家、模型、工具及管理 job_id。基础设施健康和业务成功分别表达。

展示成功率、错误分类、时延、Token、工具结果、质量反馈及评测引用。每项明确来源、时间窗、分母、去重、延迟、采样和覆盖；缺失、无权限和故障不能变为零。质量结论有评测集/规则/结果版本依据，不能用模型自评直接代替业务质量。

会话数、轮次、消息数、Trace、登录 Session 和活跃用户分别定义；现存专家数不等于历史累计创建量。

### 14.9.4 用量与预算

先做可靠计量、主体/应用/实例归属、预算和告警，再接执行端配额。Token、估算成本、实际账单分别展示；估算记录模型、定价版本、币种和时间，不冒充结算费用。

共享模型、知识与公共服务定义去重和分摊，跨实例采集不能重复累计。限额由 Runtime/Gateway 执行并回报版本；无强制执行能力时仅开放预算/告警，不能宣称硬配额生效。

### 14.9.5 知识与公共资源

对知识源/空间、公共智能体、公共插件及公共单据登记维护责任、共享范围、允许动作、来源、留存和删除规则。公共资源沿用跨组织共享，受限知识执行真实授权，不以默认知识库选择代替权限。

公共使用与内容管理分别授权；删除、禁用或回退前列出依赖，经源端执行和回读，不能仅删除 Mayfly 引用就声称资源已撤销。

### 14.9.6 自动化治理接入

保留运维 Profile 的诊断、受控执行和审查职责。外部 DSH/Codex 等通过独立服务身份及授权契约接入，写动作进入 Job。急停声明派发、实例、动作或执行器范围；停止派发不等于远端已接受任务被取消。

这些治理域可扩展 Registry、Instance、Template、Job 和观测页面，不要求第一期建设六套独立系统；开放范围由真实接口和生效证据决定。

------------------------------------------------------------------------

## 14.10 治理数据、凭据与控制台可靠性

### 14.10.1 数据分级与留存

- 地址、资源引用、状态和聚合指标按管理元数据授权。
- 参数、配置差异、输出与异常按字段白名单保存、写入前脱敏；parameters_snapshot/state_json 不能整包透存源对象。
- 聊天正文、Prompt、工具参数/结果按独立权限按需读取，默认不集中持久化、全文检索或批量导出。
- 员工资料仅保存必要字段；快照、执行证据、审计分别配置保留与清理策略，必要审计证据和正文删除分别处理。
- 审计保留申请人、审批人、执行服务、代理链、版本、目标、脱敏差异、执行/验证结果及关联 ID；一般审计权限不自动获得正文读取权。

### 14.10.2 凭据生命周期

复用现有加密底座，Secret Reference 绑定目标、用途、作用域和可使用主体。连接配置权限与使用高权限凭据执行 Action 的权限分别检查。

轮换、撤销、作用域变化更新 revision 并使关联验证失效，执行前重新授权解析。明文不进入 GET、模板、计划、快照、日志或错误回显。恢复方案同时覆盖密文和加密密钥，不能仅备份数据库。

通用 REST/脚本 Adapter 限制目标、认证范围和注册 Action，禁止任意地址/脚本绕过实例授权及执行保护。

### 14.10.3 故障隔离与恢复

Mayfly 故障时，已有业务请求由 Casdoor、Octop、Gateway 等按既有生效策略独立处理，新的管理变更暂停；目标系统本身故障不由此承诺可用。

恢复扫描持久 Job、过期租约及 UNKNOWN，先核对再继续；策略显示最后成功时间、版本和 stale 状态。补充 Job/证据备份、凭据恢复与管理端告警，按实际部署验证恢复时间和可接受数据丢失范围，不预设已达到某个 SLA。

按实例/Adapter 限制并发和失败重试，一套源系统故障不能耗尽其他实例执行资源。演练覆盖进程重启、数据库恢复、凭据不可用与源端持续超时。

### 14.10.4 产品成效与验收证据

衡量接入完整度、能力验证覆盖、从会话到根因的追溯、变更闭环率、UNKNOWN 待核对时长、策略生效覆盖和管理员跨系统切换负担。

基线、目标及口径来自试点；不以菜单数量或无数据支撑的改善比例作为成效。验收关联部署版本、目标实例、普通受权账号、负向用例及脱敏证据。

------------------------------------------------------------------------



## 14.11 五个竖向研发切片

下列落点是规划建议，目录和接口以实施时实际代码与分层规范为准；新 `internal/appops` 和 `views/appops` 路径是拟建路径，不是已实现能力。每片均使用普通受权账号和未授权账号做正负验证；写能力以真实目标端回读证据为出口。开关按实例与 Action 控制，默认关闭；开启须通过能力验证、授权和相应门禁。关闭后拒绝新建及未提交的派发，保留已批准计划及历史，不自动视为成功或删除；对已提交/UNKNOWN 的任务继续只读核对，不能假定远端已取消，必要时转人工处理。重新开启重新验证版本、凭据和授权，失效计划重新预览审批。

### 切片 1：只读目录与实例兼容

- 输入/依赖：P0-01～P0-08、P1-01/02/03/06/07；Casdoor/Octop 实例与只读接口契约、现有 ID 映射。
- 落点：拟建 `server/internal/appops/{domain,application,infra,api,init}`；复用 `server/internal/casdoor`、`server/internal/octop` 的读取及映射，前端拟建 `frontend/src/views/appops` 并复用统一 API/i18n。
- 验收/出口：登记一个产品及多个实例，旧 Octop 用户、专家、会话、资源库与 Trace 路径和历史 ID 可用；普通账号只能读授权实例，伪造实例被拒，读取失败显示 unknown；保留真实只读证据。写开关保持关闭。

### 切片 2：能力发现与 Adapter 契约

- 输入/依赖：切片 1、P0-05、P1-04/05/08，目标版本、凭据作用域及真实只读接口；Casdoor / Octop 目标端协议未确认时保持 unknown/unverified。
- 落点：拟建 appops Adapter Registry、domain Action/OperationResult、infra Adapter 和 application 能力验证，前端实例能力、健康与验证证据视图；P1-08 健康检查仅在只读契约验证后开放；不改公共接口，跨模块集成先评估授权。
- 验收/出口：P1-05 首次交付只读发现与验证；本切片扩展写 Action 门禁。三维状态独立，版本/凭据变更置 stale；只读凭据写 Action 拒绝，异步接受、响应丢失、回读失败契约测试通过；真实部署版本只读验证并记录证据。按实例/Action 开关遵循本节通用规则。

### 切片 3：最小受控任务

- 输入/依赖：切片 2、P0-08～10、P1-J01～08，审批接入及受限参数存储契约；可先使用测试 Adapter，不以 Mock 作为真实写入出口。
- 落点：拟建 appops Plan/Job/Step/Attempt 仓储、Executor、租约恢复和 API；评估 `server/internal/flow/application` 审批回调以及 `server/internal/agentops/application` 提案桥接，前端任务详情、Preview 和审批证据。
- 验收/出口：审批后改参、撤权拒绝；重复键异参拒绝；Worker 崩溃、租约过期、已提交响应丢失的故障注入与回读核对通过；只读与未授权账号不得派发。完成 P1-J07 且目标 Action 真实契约通过后才可通过 P1-J08 打开写开关。

### 切片 4：一个身份授权或开通闭环

- 输入/依赖：切片 3、P2-05、P1-J08、字段真源、Grant 和目标端授权契约；Octop 场景依赖 P2-03、P2-06～08，其他场景采用 P2-11。涉及 Octop 时须由 Octop 仓库提供服务认证、issuer/subject 绑定、准入模式、幂等、禁用及回读接口并通过契约测试；未完成则选择另一已验证场景或保持关闭。
- 落点：拟建 appops IAM/Grant、Casdoor/Octop Adapter 与 Job 编排；沿用 `internal/casdoor` 服务入口并兼容 `internal/octop` 旧关联，前端用户授权、计划与逐实例结果。
- 验收/出口：普通受权账号完成 Preview → 审批 → 执行 → 目标端回读 → 撤销与再次回读；同一登录客户端的未授权实例拒绝，存量用户人工接管不批量禁用，组撤销保留其他授权依据。故障与 UNKNOWN 单独核对，开关关闭遵循本节通用规则。

### 切片 5：配置及治理证据扩展

- 输入/依赖：切片 4、P3-03～09、P4-07/08；只读治理可提前，策略写及配额依赖 P1-J08 与 Runtime/Gateway 真实执行和回读契约。无强制执行能力时仅显示预算/告警。
- 落点：拟建 appops 配置合并、来源链、策略版本和观测关联服务；复用 Octop/Langfuse 读取和现有 Trace 入口，前端展示差异、执行/验证状态和数据覆盖。外部执行器仅以独立授权主体提出计划。
- 验收/出口：同优先级冲突拒绝，保护字段不被放宽；一次已验证配置写入和回读，显示 desired/dispatched/observed 差异；正文独立权限，缺数显示 unknown，预算与账单口径可核对；备份恢复及凭据不可用演练留证。目标未支持则相关开关关闭，已提交任务仍按通用规则核对。

------------------------------------------------------------------------

# 十五、并行开发建议

## 不建议并行定义的模块

-   Application Registry 与 Instance Manager。
-   Adapter SDK 与 Template Engine。
-   IAM User 与 Casdoor Adapter。
-   Job Engine 与模板执行模型。
-   Casdoor 新服务模型与 Octop 旧 Casdoor 模型迁移。

## 可以并行的模块

基础契约冻结后，可以并行：

-   Application Registry 后端与前端。
-   Adapter SDK 与 Generic Demo Adapter。
-   Octop Provisioning API 与 Mayfly IAM 模型。
-   Casdoor Adapter 只读契约测试与用户管理 UI。
-   Template Editor UI 与后端 Schema 校验器。

------------------------------------------------------------------------

# 十六、测试与质量门禁

## 16.1 后端

-   Domain 单元测试。
-   Application 用例测试。
-   Repository 测试。
-   Adapter 契约测试。
-   API 权限测试。
-   Migration 幂等测试。
-   并发和锁测试。
-   失败、超时、未知结果测试。

## 16.2 前端

-   Vitest 组件测试。
-   API 参数契约测试。
-   i18n Key 检查。
-   表单校验。
-   页面权限测试。
-   任务状态刷新。
-   多实例切换上下文。
-   重复点击和慢请求测试。

## 16.3 必须验收的安全场景

  编号     场景                          预期
  -------- ----------------------------- ------------------------
  SEC-01   普通用户读取 Secret           不返回
  SEC-02   前端伪造 instance_id          服务端拒绝
  SEC-03   访问未授权业务中心非公共资源  拒绝；公共资源按公共授权验证
  SEC-04   不符合实例准入模式或无授权登录 拒绝；存量迁移按批准方案处理
  SEC-05   模板执行 unsupported Action   拒绝
  SEC-06   重复提交用户创建              幂等
  SEC-07   远端写入超时                  UNKNOWN_RESULT，先核对
  SEC-08   组成员撤销                    只撤销本系统管理的授权
  SEC-09   模板覆盖 protected field      拒绝
  SEC-10   Casdoor 目录读取不完整        保留旧快照，不标记删除

补充验收：普通受权账号跨组织使用公共资源、无管理权账号管理公共内容被拒；共享登录应用直接访问未授权实例被目标端拒绝；只读凭据写 Action 被拒；审批后改参或撤权失效；多组同优先级冲突拒绝；执行成功但未回读不能显示生效；提交响应丢失、租约过期、重启及凭据不可用故障注入可恢复。用量缺失、延迟和无权限不得显示为零，硬配额须有目标端证据。

## 16.4 Definition of Done

模块完成必须满足：

-   Entity / Repository / Application / API 分层完整。
-   权限码、菜单和路由注册。
-   中英文 i18n。
-   Migration 幂等。
-   单元和集成测试通过。
-   前端 lint、type-check、build 通过。
-   真实目标 API 契约已验证。
-   错误和未知状态有明确处理。
-   审计记录完整。
-   文档与实际 API 一致。

页面能打开或 HTTP 返回 200 不代表模块验收通过。

------------------------------------------------------------------------

# 十七、Migration 与代码变更约束

当前基线：

``` go
const Version = "v1.12.3"
```

当前批次：

`server/migration/migrations/v1_12/v1_12_3.go`

必须遵守指定分支 `AGENTS.md`：

1.  先读取当前 Version。
2.  以实施时 `app.go` 的 Version 为唯一真源；Version 未提升时，以新 ID 追加当前版本已有批次。上述 `v1.12.3` 仅为指定源码基线示例，非对当前工作区版本的断言。
3.  已发布迁移 ID、顺序和定义不可修改；追加新迁移与修改历史定义分开。确需新版本时先修改 Version，再按新值建立目录和批次，不自行推导版本。
4.  同一批次迁移统一收口。
5.  每条迁移按 ID、code 或列查重并幂等；删列前先回填。
6.  历史 ID 和顺序不可修改。
7.  Casdoor 旧目录迁移必须保留旧 ID、快照和 Octop 实例关联。

正式实施前必须检查实际数据库表、索引、历史 Migration
和已有数据，再确定迁移语句。

------------------------------------------------------------------------

# 十八、第一期交付边界

第一期以“只读基线 + 一个真实受控写入闭环”为发布出口：

1. Registry、通用 Instance 最小模型与 Octop 兼容映射，保留用户、专家、会话、资源库及 Trace 观测。
2. Adapter 注册、Action/结果契约和逐实例能力验证矩阵，先接 Casdoor/Octop 已验证能力。
3. 员工字段真源、稳定身份、Grant、账号映射和存量用户接管规则。
4. 首个写入前完成最小 Job/Step/Attempt、固定计划、授权审批、幂等、租约恢复、UNKNOWN 回读、脱敏审计与步骤详情。
5. 选择一个已验证的授权/开通场景完成 Preview → 审批 → 执行 → 回读 → 撤销验证。涉及 Octop 预开通时，以跨仓库 API 为依赖，协议未验证则不开放执行。
6. 为该场景提供版本固定的基础操作定义、必要的 Group/Role 映射和配置差异；闭环验证后再泛化模板，不要求先完成完整编辑器。
7. 固化数据分级、公共资源边界与基本备份恢复；质量、用量视图从可信数据逐步扩展。

第一期暂不交付：

- 完整 BPMN、通用模板市场、任意 Go 插件动态加载。
- 自动升级所有应用、完整 CI/CD 和全集团策略自动转换。
- AI 自主执行高风险运维或外部执行器绕过 Job 写入。
- 对所有应用承诺原生 Group、硬配额、即时会话撤销或通用自动回滚。
- 全部资产发布、模型策略、预算执行与质量评测一次上线。
- 中央业务任务调度或将 Mayfly 加入每次业务请求链路。

依赖不足的能力标为未验证/不支持，不能用菜单或 Mock 测试代替真实验收。

------------------------------------------------------------------------

# 十九、最终模块实施顺序

``` text
P0 基线与契约：对象、字段真源、Grant、固定计划、结果和数据分级
  ↓
P1 Registry + Instance + 只读 Adapter + 能力验证，保留既有观测
  ↓
P1B 最小 Job + 授权审批 + 幂等/租约恢复 + 回读（首次写入门禁）
  ↓
P2 Casdoor / Octop Identity 与首个真实受控写入闭环
  ↓
P3 Group Mapping + Operation / Configuration Template + 确定性合并
  ↓
P4 复杂 Job / 条件补偿 + State Reconciler + Maintenance
  ↓
P5 WeKnora / NocoBase / S3 等 Adapter 按需求扩展
  ↓
P6 资产、策略生效、质量、预算及外部执行器治理逐项交付
```

P0/P1 为只读与契约切片；P1B/P2 为首个受控写入；P3/P4 为模板和持续治理；P5/P6 为应用及智能体治理扩展。P6 的只读观测可以复用现有 Trace 提前准备，策略写入与配额执行仍需 Job 门禁和目标端契约。

最先评审 Application/Instance、Adapter Action/OperationResult、字段真源/Grant，以及最小 Job/固定计划。首个写闭环验证后再扩大模板和应用覆盖，避免积累绕过统一内核的一次性脚本。

------------------------------------------------------------------------

## 附录：主要源码入口

-   [指定分支](https://github.com/smc-copilot/mayfly-go/tree/feature/ver1.0)
-   [指定
    Commit](https://github.com/smc-copilot/mayfly-go/commit/722ab5f58baf9c7014ed534927de6addd33713fe)
-   [AGENTS.md](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/AGENTS.md)
-   [main.go](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/main.go)
-   [Version](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/internal/pkg/config/app.go)
-   [当前
    Migration](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/migration/migrations/v1_12/v1_12_3.go)
-   [Casdoor PRD
    V2](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/docs/casdoor/2026-11-09-casdoor-management-center-prd-v2.md)
-   [Casdoor Service
    API](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/internal/casdoor/api/services.go)
-   [Octop Instance
    Entity](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/internal/octop/domain/entity/instance.go)
-   [Octop Business
    API](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/internal/octop/api/business.go)

------------------------------------------------------------------------

**文档结论：** 本次研发拆分以指定分支现有代码为起点。Casdoor 服务目录和
Octop
运维模块优先复用；新增工作集中在通用应用注册、实例抽象、Adapter、集团身份编排、模板、任务和期望状态管理。所有目标应用写能力必须以真实
API 契约和负向权限测试为验收依据。
