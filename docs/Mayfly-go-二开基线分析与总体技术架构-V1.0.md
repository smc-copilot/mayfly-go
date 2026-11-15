# Mayfly-go 二开基线分析与总体技术架构 V1.0

> 文档版本：V1.0\
> 编制日期：2026-11-14\
> 项目：集团智能体平台\
> 目标产品：Mayfly Enterprise\
> 状态：指定分支源码基线与总体架构建议稿；不是生产环境验收报告。

## 0. 文档依据与适用范围

### 0.1 指定源码基线

本文件以用户指定的仓库分支为唯一源码基线，不以 Dromara
上游默认分支或其他分支替代。

  项目          基线
  ------------- ------------------------------------------------
  仓库          `https://github.com/smc-copilot/mayfly-go`
  分支          `feature/ver1.0`
  核查 Commit   `722ab5f58baf9c7014ed534927de6addd33713fe`
  Commit 时间   2026-11-13 07:09:41 UTC
  应用版本      `server/internal/pkg/config/app.go`：`v1.12.3`
  Go 版本       `server/go.mod`：`go 1.27`
  后端          Go、Gin、GORM、自定义 IOC
  前端          Vue 3、TypeScript、Vite、Element Plus、Pinia

源码入口：

-   [feature/ver1.0
    分支](https://github.com/smc-copilot/mayfly-go/tree/feature/ver1.0)
-   [基线
    Commit](https://github.com/smc-copilot/mayfly-go/commit/722ab5f58baf9c7014ed534927de6addd33713fe)
-   [AGENTS.md](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/AGENTS.md)
-   [Go
    module](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/go.mod)
-   [应用版本](https://github.com/smc-copilot/mayfly-go/blob/feature/ver1.0/server/internal/pkg/config/app.go)

### 0.2 证据口径

本文区分：

-   **分支已存在**：在指定 Commit 的源码、迁移、API
    或前端页面中找到实现。
-   **部分实现/待验收**：已有模型、客户端或页面，但没有完整业务闭环，或项目文档明确仍有验收阻塞。
-   **规划新增**：本次集团应用运维平台建设目标，不代表当前代码已经具备。

本文件是源码静态核查与架构设计，不代表已经在生产环境执行构建、部署、迁移或端到端验收。生产能力状态必须以实际部署版本和现场验收记录为准。

------------------------------------------------------------------------

### 0.3 本轮评审更新（2026-11-14）

本轮将管理与治理控制台评审结论并入 V1.0，保留文件名、文档版本和指定源码基线。新增模型、契约、任务与验收均属于目标设计，不表示当前代码已经实现。

更新重点：最小 Job 前置、身份真源与 Grant、实例授权、不可变审批计划、执行与验证状态分离、确定性配置合并，以及智能体资产、策略、质量、用量和控制台可靠性。能力状态继续遵循 0.2 的证据口径，本次修订不构成生产验收。

------------------------------------------------------------------------

# 一、产品定位

## 1.1 产品定义

Mayfly-go 二开项目定义为：

**Mayfly Enterprise——集团智能体平台的资源、应用生命周期与治理控制台。**

Mayfly 是集团智能体平台的管理控制面（Control Plane），服务平台管理员、运维、审计及获授权的业务管理员。它管理基础资源、应用与实例、身份及授权意图、配置与运维模板、受控管理任务，以及智能体资产、策略和运行治理证据。

产品主线为“应用 → 实例 → 用户 → 专家 → 会话 → Trace → 受控处置与复核”。Mayfly 负责治理策略的版本、审批、下发和生效核对；Octop、Agent Gateway 等目标系统负责实际调用时的鉴权、路由、工具限制和配额执行。Mayfly 不进入员工每次业务请求的同步依赖链路。

它不负责承载 Octop、WeKnora 等应用本身的业务运行，也不取代
Casdoor、NocoBase 或其他应用的原生业务能力。

## 1.2 核心管理范围

  管理领域       Mayfly 职责
  -------------- --------------------------------------------------
  基础资源       服务器、GPU、数据库、缓存、队列、文件、容器
  应用产品       应用类型、版本、Adapter、能力和默认模板
  应用实例       运行实例、地址、凭证引用、依赖资源和健康状态
  用户生命周期   集团用户档案、应用授权、用户映射、初始化和回收
  用户分组       集团用户组、成员关系、目标应用 Group / Role 映射
  配置管理       应用默认、实例、用户组和用户配置
  运维模板       初始化、配置、巡检、备份、维护等可复用操作
  任务执行       Preview、审批、执行、重试、补偿、验证和审计
  应用维护       健康检查、配置漂移、备份恢复、重启、升级和下线
  智能体资产     专家、Prompt、技能、工具、连接器和知识源的元数据、依赖及发布
  运行策略       模型与工具准入、代理授权、策略下发与目标端生效证明
  运营观测       业务成功率、错误、时延、质量反馈、Token 和可核对用量
  公共资源       公共智能体、知识、插件和单据的共享范围、动作权限与审计

## 1.3 各产品职责边界

  ------------------------------------------------------------------------------------------------
  产品                    权威职责                                        Mayfly 不应重复建设
  ----------------------- ----------------------------------------------- ------------------------
  Casdoor                 身份认证、凭据、OIDC、SSO、远端组织和应用规则   不重建认证服务器

  Octop                   Agent Runtime、专家、会话、工具执行             不实现 Agent Runtime

  WeKnora                 知识库、文档解析、RAG、知识空间                 不复制知识库运行时

  NocoBase                表单、列表、报表、业务页面                      不建设第二套低代码平台

  MinIO / Filez           文件和对象存储                                  不实现对象存储

  PostgreSQL / Redis /    数据持久化和中间件                              不替代数据库和队列
  Kafka                                                                   

  Agent Gateway           API、MCP、连接器的运行时治理                    不把 Mayfly 变成 Agent
                                                                          Gateway
  ------------------------------------------------------------------------------------------------

**Langfuse** 是 LLM 调用与节点 Trace 的观测真源。Mayfly 复用已有会话追踪读取能力，聚合元数据和指标、按独立权限读取正文，不复制完整追踪存储或重建观测平台。

Mayfly
可以登记和调用上述产品的管理接口，但最终执行权、业务规则和数据所有权仍属于目标应用。

## 1.4 产品核心原则

1.  管理期望状态，不接管应用运行时。
2.  一个应用产品定义可以对应多个应用实例。
3.  一个集团用户只维护一份集团身份映射，目标应用各自保留本地用户。
4.  集团用户组与目标应用原生用户组分离，通过 Adapter 映射。
5.  模板描述可复用操作，Adapter 负责目标应用实际执行。
6.  有副作用的操作统一进入 Job，具备幂等、验证、审计和补偿。
7.  应用能力必须显式声明；不支持的能力不能伪装成支持。
8.  第一阶段采用模块化单体，后续按实际负载拆分 Worker。
9.  首个远端写入前交付最小 Job、授权、固定计划审批、幂等和回读恢复。
10. 身份归属、应用准入与资源共享分别建模，公共资源延续跨组织共享规则。
11. 审批绑定不可变计划，执行前重验身份、授权、目标状态和版本。
12. 业务 Run、Mayfly 运维 Agent Run 和管理 Job 分域，以关联 ID 贯通审计。
13. 已保存、已下发和目标端已生效分别记录，未知状态不能标为成功。

------------------------------------------------------------------------

# 二、集团平台中的总体位置

## 2.1 逻辑架构

``` mermaid
flowchart TB
    USER["集团员工 / 管理员"]
    subgraph CONTROL["集团统一控制面"]
        MAY["Mayfly Enterprise"]
        CAS["Casdoor"]
        PORTAL["集团统一门户"]
    end
    subgraph OPS["Mayfly 管理域"]
        RES["资源管理"]
        APP["应用注册与实例管理"]
        IAM["用户 / 用户组 / 应用授权"]
        TPL["运维模板 / 配置模板"]
        JOB["任务执行 / 审批 / 审计"]
        STATE["期望状态 / 实际状态 / 漂移检测"]
        GOV["智能体资产 / 策略 / 运行治理证据"]
    end
    subgraph SHARED["集团公共应用"]
        WK["WeKnora"]
        NB["NocoBase"]
        FILE["MinIO / Filez"]
        GW["Agent Gateway"]
        LF["Langfuse"]
    end
    subgraph A["业务中心 A"]
        OCTA["Octop-HR"]
        DBA[("PostgreSQL-HR")]
        APIA["业务 API-HR"]
    end
    subgraph B["业务中心 B"]
        OCTB["Octop-CRM"]
        DBB[("PostgreSQL-CRM")]
        APIB["业务 API-CRM"]
    end
    USER --> PORTAL
    PORTAL --> CAS
    MAY --> RES
    MAY --> APP
    MAY --> IAM
    MAY --> TPL
    MAY --> JOB
    MAY --> STATE
    MAY --> GOV
    GOV --> GW
    GOV --> LF
    APP --> WK
    APP --> NB
    APP --> FILE
    APP --> OCTA
    APP --> OCTB
    IAM --> CAS
    IAM --> OCTA
    IAM --> OCTB
    OCTA --> GW
    OCTB --> GW
    GW --> APIA
    GW --> APIB
    APIA --> DBA
    APIB --> DBB
```

图中 Mayfly 与目标应用之间的调用属于管理面调用；员工日常业务请求仍由
Casdoor、Octop、NocoBase、WeKnora 等应用自身处理。

## 2.2 五类核心对象

  对象                     定义                  示例
  ------------------------ --------------------- --------------------------
  Resource                 基础设施资源          machine-001、postgres-hr
  Application Definition   应用产品类型          Octop、WeKnora
  Application Instance     实际运行实例          Octop-HR
  Identity                 集团用户              employee-001
  Template                 可复用运维/配置定义   octop-user-provision-v1

另有 Adapter、Grant、Job、Desired State、Observed State 等支撑对象。

**Application Definition 与 Casdoor 远端 Application 必须区分。** 前者是
Mayfly 管理的产品类型，后者是 Casdoor 中的 OAuth/OIDC
应用对象。两者通过绑定关系关联，不能共用同一张表。

------------------------------------------------------------------------

## 2.3 授权对象与运行执行关系

- Application Definition 是产品类型；Casdoor Application 是登录客户端；Application Instance 是部署实例，三者独立标识、显式绑定。
- Grant 表示主体对应用、实例或资源的授权意图，不能从门户可见性或账号存在性推导。
- 同一 Casdoor Application 对应多个实例时，实例差异授权由目标应用或 Gateway 验证作用域；登录成功不代表可访问全部实例。
- 专属应用按权限准入；既有公共知识库、公共智能体、公共 Business UI Plugin 和全部公共单据按跨组织、跨应用共享规则使用。共享不改变用户真实组织归属，仍需识别主体、资源和允许动作。
- 公共资源使用权和内容管理权分别授权；受限知识按其真实授权控制，不得把组织或业务中心直接用作所有公共数据的过滤条件。
- Mayfly 管理账号、Casdoor 员工身份、Octop 本地用户和自动化服务主体分别保存，以稳定来源标识关联。

------------------------------------------------------------------------

# 三、指定分支源码基线分析

## 3.1 技术架构与开发规范

指定分支 `AGENTS.md` 要求：

-   后端遵循 `api → application → domain → infra`。
-   Go 使用 Gin、GORM、自定义 IOC。
-   前端使用 Vue 3 Composition API、TypeScript、Vite、Element
    Plus、Tailwind CSS、Pinia。
-   前端展示文本必须通过 i18n，禁止硬编码。
-   前端请求必须通过统一 API 封装，禁止直接 axios。
-   Application / Domain / Infra 层不允许使用 `biz.ErrIsNil`，应返回
    error。
-   新增公共接口前评估 `pkg/` 和 `common/` 的影响。

标准模块结构：

``` text
server/internal/{module}/
├── api/              # HTTP 路由、参数绑定、响应
│   ├── form/
│   └── vo/
├── application/      # 业务编排、事务、用例
│   └── dto/
├── domain/           # 领域实体和接口
│   ├── entity/
│   └── repository/
├── infra/            # 数据库和外部服务适配
│   └── persistence/
├── imsg/             # 后端国际化消息
└── init/             # IOC、路由和启动任务
```

`server/main.go` 通过 blank import 注册各模块的 `init`
包。新增模块需要接入同样的初始化机制。

## 3.2 原生能力复用清单

  --------------------------------------------------------------------------------------------
  现有模块                当前作用                                    二开策略
  ----------------------- ------------------------------------------- ------------------------
  `internal/machine`      主机、SSH、终端、脚本、主机指标             复用

  `internal/db`           数据库实例、连接、SQL、备份/迁移相关能力    复用

  `internal/docker`       Docker 容器管理                             复用

  `internal/redis`        Redis 管理                                  复用

  `internal/mq`           消息队列管理                                复用

  `internal/file`         文件管理                                    复用并评估对象存储扩展

  `internal/flow`         流程和审批基础                              评估复用

  `internal/alert`        告警和通知                                  复用

  `internal/agentops`     AI 运维相关能力                             后续集成

  `internal/sys`          Mayfly 自身账号、角色、资源权限             复用 Mayfly 管理权限

  `internal/tag`          标签树、团队、团队成员、资源关联            复用运维人员和资源分组

  `internal/casdoor`      Casdoor 服务管理、组织目录、快照和同步      重点扩展

  `internal/octop`        Octop                                       复用并扩展
                          实例登记、健康监控、业务只读读取、Casdoor   
                          关联                                        
  --------------------------------------------------------------------------------------------

结论：新增 Application Operations
模块不应重做机器、数据库、Docker、凭证和审批基础设施。重点是建立统一
Application / Instance / Identity / Template / Job 模型。

## 3.3 Casdoor 模块的真实状态

指定分支存在两个相关层次。

### A. `server/internal/casdoor`

已存在：

-   `Service`：一套 Casdoor 后端服务登记。
-   `ManagementCredential`：管理 Client ID / Secret 的独立密文对象。
-   `ServiceOrganization`：服务下发现的组织。
-   `ServiceScope`：Mayfly 本地账号对服务的读/管理范围。
-   旧 `Connection`：按组织保存目录同步上下文。
-   `Application` / `User`：远端目录快照。
-   `DirectoryObject`：角色、群组、权限投影。
-   `ManagedApplication` / `Change`：管理对象和变更记录模型。
-   OAuth Client Credentials：后端换取 Bearer Token、缓存并到期重取。
-   组织发现、应用/用户/角色/群组/权限读取和分项同步。
-   服务、组织、应用、用户、目录对象和操作记录 API。
-   前端 Casdoor 服务、应用、用户、授权对象、操作记录页面。

关键代码：

-   `server/internal/casdoor/domain/entity/service.go`
-   `server/internal/casdoor/domain/entity/directory.go`
-   `server/internal/casdoor/domain/entity/management.go`
-   `server/internal/casdoor/application/services.go`
-   `server/internal/casdoor/infra/client/oauth.go`
-   `server/internal/casdoor/infra/client/management.go`
-   `server/internal/casdoor/api/services.go`
-   `frontend/src/views/casdoor/`

当前限制：

-   服务级连接、组织发现和目录读取已有基础。
-   `AccessManagement.vue` 明确是只读展示。
-   `ManagementClient`
    有限支持读取用户/角色、更新用户显示名/邮箱、更新应用显示名、替换角色用户列表等协议方法。
-   这些客户端方法不等于完整 Mayfly 用户/授权管理 API、Preview / Apply /
    ReadBack 和生产写入闭环。
-   Casdoor PRD V2
    明确列出用户激活、原生授权语义、写操作和生产验收待完成项。

### B. `server/internal/octop` 中的旧 Casdoor 目录集成

还存在：

-   `CasdoorConnection`
-   `CasdoorApplicationSnapshot`
-   `CasdoorUserSnapshot`
-   `CasdoorAuthRelation`
-   `OctopIdentityLink`
-   `OctopInstance.CasdoorConnectionId`
-   `OctopInstance.CasdoorAppSnapshotId`

该模型主要服务于 Octop 实例与 Casdoor
目录的读取、身份候选匹配和人工确认关联。

**后续以 `internal/casdoor` 服务级模型为主，逐步将 Octop 实例关联到统一
Casdoor Service / Organization / Application。** 保留旧快照、ID
和业务关联，使用兼容映射迁移，不能直接删表。

## 3.4 Octop 运维模块的真实状态

`server/internal/octop/domain/entity/instance.go` 已定义
OctopInstance，包含：

-   Code、Name、Center。
-   MachineId、ApiURL。
-   CLI / systemd 启动模式。
-   PostgreSQL DbId / DbName。
-   Casdoor 连接与应用快照引用。
-   采集开关、维护状态、采样间隔。
-   CPU、内存、磁盘告警阈值。
-   最近健康和采集状态。

当前已有：

-   Octop 实例登记、编辑、删除。
-   主机 SSH、Octop HTTP、PostgreSQL 连通检查。
-   健康和指标采集。
-   systemd 实例重启。
-   远程业务用户、专家、会话、模板、技能包只读读取。
-   Casdoor 用户与 Octop 用户人工身份关联。
-   会话关联 Langfuse Trace / Observation，以及独立权限控制的按需正文读取（`internal/octop/api/trace.go`）。

读取依赖逐实例数据库、Octop API、Langfuse 项目和身份关联的实际验证；通用实例映射须保留现有用户、专家、资源库、会话和追踪路径。

当前 `internal/octop/api/business.go` 业务接口以 GET
读取为主。不能把它视为用户创建、用户组创建或权限下发 API。

**用户初始化需要 Octop 项目同步增加独立的 Provisioning API。**

## 3.5 Mayfly 自身账号、团队与集团用户的边界

-   `sys.Account` 是 Mayfly 运维平台登录账号。
-   `sys.Role` 是 Mayfly 自身权限角色。
-   `tag.Team` / `TeamMember` 是 Mayfly 运维团队和成员。

它们不是集团员工在 Casdoor / Octop / WeKnora / NocoBase
中的业务身份和用户组。

新增集团用户管理必须建立独立的 `iam_user`、`iam_group` 和应用绑定模型。

## 3.6 Migration 基线

当前：

``` go
// server/internal/pkg/config/app.go
const Version = "v1.12.3"
```

迁移文件：

`server/migration/migrations/v1_12/v1_12_3.go`

该批次已包含 Octop 实例、Casdoor 旧目录和 Casdoor 新服务级模型迁移。

必须遵守 `AGENTS.md`：

1.  `Version` 是迁移版本唯一真源。
2.  版本未提升时，新增迁移只能追加到当前版本已有批次文件。
3.  禁止自行创建 `v1_12_4.go` 或新版本目录。
4.  若进入新版本，先修改 Version，再建立新版本目录和批次文件。
5.  已发布迁移 ID、顺序和定义不得修改。
6.  每条迁移必须幂等。
7.  同一批次迁移统一收口在同一个文件。

------------------------------------------------------------------------

# 四、模块 PRD 与研发任务

# M1：Application Registry

## 目标

建立集团应用产品目录，解决一个应用类型对应多个运行实例、多个实例复用同一
Adapter 和模板的问题。

例如：

``` text
Application Definition: octop
    ├── Octop-HR
    ├── Octop-CRM
    └── Octop-Finance
```

## 功能需求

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

Action 名称采用规范注册表：开通示例 `user.ensure` 以 `user.preprovision_sso` 为前置，`user.verify` 用于回读；原生 `user.create` 等能力经 Adapter 显式映射，不按字符串相似推导。

### REG-FR-04 默认模板绑定

应用可绑定用户初始化、用户组、配置、健康检查和维护模板。必须绑定具体模板版本，不使用
`latest` 作为生产执行版本。

## 目标数据模型

`app_definition`：

  字段              类型           约束
  ----------------- -------------- --------------
  id                uint64         主键
  code              varchar(64)    唯一
  name              varchar(128)   必填
  category          varchar(32)    必填
  vendor            varchar(128)   可空
  status            varchar(16)    状态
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

`instance_capability` 保存 instance_id、capability_code、app_version、adapter_version、credential_scope_revision、verification_status、enabled、verified_at、expires_at、evidence_ref 和 error_code。版本、配置或凭据作用域变化使相关验证失效。

## 目标 API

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

## 页面

``` text
应用中心
├── 应用产品目录
├── 应用产品详情
├── 应用能力
├── Adapter 绑定
└── 默认模板
```

列表展示应用名称、编码、类别、Adapter、兼容版本、能力数量、状态和实例数量。

## 研发任务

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

## 验收

-   一个 `app_code` 只有一条有效定义。
-   一个 Application Definition 可对应多个实例。
-   能力必须显式声明。
-   unsupported 不能被当作 supported。
-   Casdoor 远端 Application 不得混入产品定义表。
-   停用应用定义不级联删除实例和历史 Job。

------------------------------------------------------------------------

# M2：Application Instance Manager

## 目标

建立通用应用实例登记、连接、资源依赖和状态管理。

## 当前代码复用

当前 `internal/octop` 已实现 Octop 专用实例。第一阶段不重写
OctopInstance，而是建立通用 Instance Manager，并为现有 OctopInstance
提供兼容映射。

## 功能需求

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

## 目标数据模型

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

## 目标 API

-   `GET/POST /api/appops/instances`
-   `GET/PATCH /api/appops/instances/{id}`
-   `POST /api/appops/instances/{id}/test`
-   `GET /api/appops/instances/{id}/capabilities`
-   `GET/PUT /api/appops/instances/{id}/resources`
-   `GET /api/appops/instances/{id}/health`

## 研发任务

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

## 验收

-   一个 Octop 产品可登记多个实例。
-   实例依赖资源不重复保存资源凭证。
-   删除应用定义不能级联删除实例和资源。
-   旧 Octop 页面和监控功能继续可用。
-   一个 Casdoor Application 可以关联多个 Octop 部署实例。

------------------------------------------------------------------------

# M3：Adapter SDK

## 目标

定义所有应用接入 Mayfly 的统一适配协议。

## 当前代码复用

`internal/casdoor/domain/integration` 和 `IntegrationRegistry`
已有可选业务资源 Adapter 的局部设计，但不是完整通用 Application Adapter
SDK。建议新增独立 App Adapter Registry。

## 接口拆分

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

## Action 与统一结果契约

每个注册 Action 声明稳定 code、所需 capability、输入/输出 Schema、读写风险、幂等作用域、可重试条件、回读方法、异步查询和补偿前置条件。上述类型方法是目标端口示意，写操作还须接入统一 Executor 结果契约。

`OperationResult` 至少包含：

- execution_status：not_submitted / accepted / succeeded / failed / unknown。
- verification_status：not_checked / pending / verified / mismatch / unknown。
- remote_object_ref、remote_operation_id、目标 revision 和脱敏输出摘要。
- error_code、错误类别（拒绝、参数、冲突、暂时故障、未知结果）、回读线索。
- 重试建议及必要等待时间；是否重试由 Job 按 Action 契约决定。

远端已接受不等于业务已生效。提交结果未知先回读或人工核对，不能只返回普通 error 后统一重发。契约测试覆盖异步接受、提交后响应丢失与回读失败。

## Adapter Manifest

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

## 执行上下文

每次 Adapter 操作必须由服务端构造：

-   actor_id
-   job_id
-   app_instance_id
-   credential_ref
-   idempotency_key
-   deadline
-   audit_context。
-   requesting_subject、initiating_agent、approver_id、executor_service_id（适用时）。
-   grant_ref/revision、plan_id/hash、policy_version、attempt_id、lease_token。
-   目标前置 revision 及关联 request/run/trace ID。

服务端验证实例可见性、Action 权限和凭据引用范围；创建任务时的授权不能代替执行前检查。管理凭据不能成为普通用户或 Agent 的隐式授权。

前端不能覆盖执行人、目标实例、凭证引用和授权范围。

## 第一阶段实现策略

1.  编译期注册内置 Adapter。
2.  先实现 Casdoor 和 Octop Adapter。
3.  增加 Generic REST Adapter。
4.  后续增加受控 Script / S3 Adapter。
5.  暂不引入 Go `plugin` 动态加载。

## 研发任务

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

## 验收

-   Adapter 可以只实现自己支持的能力。
-   不支持的能力明确返回 unsupported。
-   Adapter 不接收前端明文 Secret。
-   目标实例、用户和组织身份由服务端验证。
-   所有 Adapter 通过契约测试。

------------------------------------------------------------------------

# M4：Identity Provisioning

## 目标

建立集团用户生命周期管理和跨应用用户初始化机制。

Mayfly 管理员工档案投影、授权意图、跨系统映射和初始化任务；Casdoor 是统一身份认证来源；目标应用保留本地用户和内部角色。

## 字段真源与管理权

实施前按字段冻结责任矩阵：

| 数据 | 权威来源及职责 | 冲突处理 |
| --- | --- | --- |
| 工号、姓名、部门和在职状态 | 如接入 HR/员工目录，以其为准；未接入时明确唯一维护系统 | 不允许 Mayfly 与 Casdoor 双向无条件覆盖 |
| 认证 Subject、issuer、凭据和认证状态 | Casdoor 及明确绑定的身份提供方 | Mayfly 保存稳定引用和观测状态，不维护员工认证凭据 |
| 应用/资源授权意图 | Mayfly 管理的 Grant 和审批计划 | 保存来源、管理方、有效期及 revision |
| 目标账号、角色和会话实际状态 | 目标应用 | 回读差异，不把本地期望写成远端事实 |

`iam_user` 创建/编辑仅修改本系统有管理权的字段；外部主数据只读或通过指定源系统变更。同步保存来源标识、源 revision、时间和完整性；读取失败或分页不完整不能推导删除。

人工接管、身份合并、迁移和外部变更冲突保留证据，差异进入待核对，不默认自动覆盖。

## 功能需求

-   创建集团用户档案。
-   关联 Casdoor 身份。
-   按字段管理权更新资料，外部主数据采用来源同步或源系统变更流程。
-   启用 / 禁用。
-   用户组成员关系。
-   分配应用实例授权。
-   查看目标应用本地用户映射。
-   初始化、重试和状态核对。
-   离职回收和审计。

## 目标数据模型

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

身份唯一键应基于稳定 Subject / Source
ID，不使用邮箱、用户名和显示名跨组织自动合并。

`app_access_grant`：

- grant_id、subject_type/id（员工、组或服务主体）。
- target_type/id（应用、实例或资源）、resource_scope、allowed_actions。
- source_type/ref、managed_by、policy_version、revision。
- valid_from、expires_at、生命周期状态、撤销原因和审批引用。
- 目标端授权引用、验证状态、最近核对时间与错误码。

Grant 与账号绑定分别表达授权和映射；账号存在不等于有访问权。撤销组授权前计算剩余直接、组及公共授权依据，仅撤销 Mayfly 管理且已无有效依据的关系。

## Casdoor 特殊约束

-   `internal/casdoor` 是唯一 Casdoor Service 入口。
-   管理 Client Credentials 应用与普通员工身份分离。
-   `built-in` 原生保护不能自动关闭。
-   用户目标组织由身份策略配置，不写死在 Service 连接字段。
-   保留真实组织归属，不以示例组织 `twenty` 作为集团默认值。明确采用统一归属策略时，须另行评审并保留原身份与迁移记录。
-   用户创建必须先验证目标组织和激活/外部认证路径。
-   当前现场版本的用户创建能力仍需核实，未验证前不开放自动创建。

## Octop 特殊约束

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
-   按实例配置 preprovision-only / authorized-JIT / manual-import，仅开放已验证且获批准的模式，禁止无授权 JIT。
-   preprovision-only 拒绝未开通用户；存量合法用户通过人工核验及稳定 Subject 绑定接管，不能因缺少 Mayfly 映射而批量禁用。
-   禁用/回收验证本地访问、有效会话、API Key 和服务凭据撤销范围；无法即时撤销的部分显示残余窗口、限制与人工处置方式。
-   角色和权限不能由普通用户 API 任意提升。

## 初始化状态

初始化与业务生命周期分别建模：

- 用户生命周期：active / suspended / departed，由明确主数据与认证策略驱动。
- Grant 生命周期：pending_approval / active / expired / revoked。
- 每实例开通：not_started / pending / running，结果为 succeeded / partial_failed / failed / unknown；重试新增 attempt 并保留原结果。
- 账号绑定实际状态：active / disabled / revoked / unknown，以回读为准。
- 验证状态：not_checked / pending / verified / mismatch / unknown。

每个应用独立保存结果；执行成功但未回读不能显示访问已生效。部分成功保留成功步骤，失败和 UNKNOWN 单独核对。所有开通/撤销写操作依赖 M8 最小 Job，在 P1B 门禁通过后执行。

## 研发任务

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

## 验收

-   一个集团用户在 Casdoor 只存在一份身份。
-   同一用户可映射多个 Octop 实例本地账号。
-   重复初始化不重复创建。
-   不使用邮箱或姓名自动合并账号。
-   Octop 用户必须绑定稳定外部身份。
-   目标应用初始化失败时可单独重试。
-   禁用后真实访问被阻断，而不只是隐藏门户入口。

------------------------------------------------------------------------

# M5：Group & Role Mapping

## 目标

统一管理集团用户组，并映射到目标应用支持的 Group、Role 或 Permission。

## 功能需求

-   创建、编辑、停用集团用户组。
-   添加 / 移除成员。
-   绑定一个或多个应用实例。
-   配置集团组到远端 Group 的映射。
-   配置集团组到远端 Role 的映射。
-   执行成员同步。
-   比较期望成员和实际成员。
-   只撤销由 Mayfly 管理的成员关系。

## 目标数据模型

-   `iam_group`：集团用户组。
-   `iam_group_member`：成员关系。
-   `app_group_binding`：远端用户组映射。
-   `app_role_mapping`：角色映射。

## 研发任务

  Task      内容
  --------- --------------------
  GRP-001   Group Entity
  GRP-002   成员管理
  GRP-003   App Group Binding
  GRP-004   Role Mapping
  GRP-005   Group Sync Job
  GRP-006   Group 差异页面
  GRP-007   成员增删和撤销测试

## 验收

-   一个集团组可映射多个应用实例。
-   不支持原生 Group 的应用可以映射 Role。
-   移除集团成员只撤销 Mayfly 管理的授权。
-   外部创建的 Group / Role 不得被误删。
-   用户组同步支持幂等和部分失败。

------------------------------------------------------------------------

## 授权来源与成员关系管理

组同步以 managed_by + source_ref + remote_relation_ref 标识管理关系。保留远端人工成员及外部角色，禁止整组替换覆盖未接管关系。同一资格来自多个组或直接授权时，先计算剩余有效依据，再撤销。

------------------------------------------------------------------------

# M6：Operation Template Engine

## 目标

把应用初始化和维护操作从固定脚本变成可版本化、可复用的声明式模板。

## 模板类型

  类型            示例
  --------------- ----------------------
  Provision       用户初始化
  Identity        用户组和角色配置
  Configuration   Octop 默认配置
  Maintenance     健康检查、备份、重启
  Lifecycle       启用、禁用、下线

## 模板示例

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

## 功能需求

-   模板创建、编辑和发布。
-   模板版本不可变，发布版本固定 Action、参数 Schema 与能力映射。
-   Job 固定模板/Adapter/策略版本和参数摘要，审批绑定不可变计划。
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

## 研发任务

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

## 验收

-   已发布版本不可覆盖。
-   模板只能调用注册的 Adapter Action。
-   unsupported Action 无法绕过。
-   参数在执行前校验。
-   旧 Job 可以引用原模板版本复现。

------------------------------------------------------------------------

# M7：Configuration Template Engine

## 目标

统一管理应用实例、用户组和用户配置。

## 配置作用域

``` text
集团默认配置
  -> 应用产品默认配置
     -> 应用实例配置
        -> 用户组配置
           -> 用户个性化配置
```

## 功能需求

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

## 合并与冲突规则

- 默认配置与强制策略分别保存；默认值可按授权覆盖，强制限制不能被低层作用域放宽。
- 用户属于多个组时使用显式、可审计优先级；同优先级冲突拒绝并解释，不能按查询顺序决定。
- Schema 明确标量覆盖、对象逐字段合并、集合按稳定键合并或整体替换；显式删除区分未提供和空值。
- 角色、工具、模型与预算按各自策略计算，不能用通用集合并集扩大授权。
- Preview 展示每项来源、覆盖链、强制限制和冲突；缺少目标端执行/回读能力的字段不开放下发。
- 以下 token_quota 为能力示例，仅在执行端能强制执行且可回读时启用，不表示当前 Octop 已支持。

## 示例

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

## 目标数据模型

-   `config_template`
-   `config_template_version`
-   `config_binding`
-   `config_parameter`
-   `config_snapshot`
-   `config_diff`

## 研发任务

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

## 验收

-   不同实例复用同一模板但使用不同参数。
-   Secret 不进入模板明文、前端和日志。
-   低级作用域不能覆盖受保护字段。
-   应用配置写入后必须回读验证。
-   配置失败保留旧快照和错误原因。

------------------------------------------------------------------------

# M8：Job Execution & State Reconciler

## 目标与交付先后

用户初始化、授权变更、模板应用、配置同步、策略下发和应用维护写操作统一进入 Job。

**最小 Job 内核在第一条远端写入前完成（第十二章 P1B）。** 初期使用版本固定的服务端操作定义，不依赖完整模板编辑器；P4 扩展复杂模板 DAG、条件补偿与通用 Reconciler，不能到 P4 才建设基本执行保护。

## 状态与恢复操作分离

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

## 不可变 Preview 与审批计划

`operation_plan` 固定以下内容，并计算服务端 plan_hash：

- 目标应用、实例、远端对象及作用域。
- Action、模板/Adapter 固定版本、参数 Schema 与脱敏参数摘要。
- policy_version、Grant 引用/revision、必要前置状态 revision。
- 申请人、发起 Agent、代理关系、风险、审批策略及有效期。
- 凭据引用及所需能力范围，不包含明文；执行时重新授权解析。

执行所需的非凭据参数保存在受限、版本不可变的参数对象中，计划摘要覆盖其真实内容；展示与审计只输出脱敏副本。执行器仅解析该计划绑定的参数版本，不能使用审批后的可变表单值。凭据始终通过服务端授权引用解析。

审批绑定 plan_id / plan_hash。执行前重验主体、授权、目标、版本和有效期；目标或参数变化重新生成计划。前置状态、策略、权限变化导致原条件不满足时，停止并重新预览/审批。

## 持久执行、恢复与补偿

- Job/Step/attempt、计划与审批关系持久化；入队和状态更新不能留下无人领取的已提交任务。按数据库能力选择事务任务表或 outbox，并验证提交后崩溃恢复。
- Worker 保存 owner、lease_token、lease_expires_at 和心跳；过期执行者不得覆盖新领取者结果。目标端不支持防重复时，接管先回读，不能假定旧远端动作已停止。
- 幂等键限定目标与动作，同键同参复用结果、同键异参拒绝；本地幂等不构成远端 exactly-once 保证。
- 冲突锁按实例与远端对象/动作冲突域定义；恢复/升级可锁实例，独立账号操作按契约细分。
- Executor 消费统一 OperationResult；已提交但响应丢失进入 UNKNOWN，按远端操作 ID 或稳定对象身份查询，不盲目重发。
- 重试仅针对允许的错误；拒绝、参数错误和冲突不默认重试。超时、最大次数和退避有上限。
- 取消停止后续派发，不宣称已接受的远端动作必然被撤回；继续回读事实。
- 补偿依赖 Action 声明与当前前置状态，保护原有账号、外部成员和共享资源。不可逆或无法核对的动作进入人工处理，不承诺通用自动回滚。
- 多应用部分成功保留成功结果，失败目标独立恢复；UNKNOWN 不触发未经核对的逆向删除。

## 目标数据模型

- `operation_plan`：plan_id/hash、目标、固定版本、受限不可变参数对象引用与摘要、脱敏展示、前置 revision、Grant/审批策略及 expires_at。
- `operation_job`：job_id/type、plan_id、actor_id、requesting_subject、initiating_agent、executor_service_id、关联 request/run/trace ID、审批/执行/验证状态、idempotency_key 和起止时间。
- `operation_job_step`：job_id、step_code、依赖、adapter_code/version、action_code、脱敏输入/输出摘要、远端对象/操作引用和错误类别。
- `operation_attempt`：attempt_id、step_id、attempt_no、lease_token、owner、lease_expires_at、心跳、提交/回读证据与起止时间。
- `desired_state_snapshot`：target_type/id、state_version、policy_version、管理字段、脱敏状态及 checksum。
- `observed_state_snapshot`：target_type/id、远端 revision、observed_at、完整性、脱敏状态、checksum 和证据引用。

## Desired / Observed 与漂移治理

分别记录期望版本、已下发版本和目标端确认版本；读取失败或过期标记 unknown/stale，不能直接当作漂移。

只比较 Mayfly 管理的字段；外部人工变更、外部管理字段及保护字段分别处理。修复先生成差异和新计划，经授权审批后执行。持续失败暂停并告警，设置重试上限、节流和作用域急停，避免反复覆盖源端。

## 现有 AgentOps 与外部执行器衔接

Mayfly 运维 Agent、外部执行器在明确授权范围内提出计划，通过统一 Job/审批链执行写动作。复用现有一次性工具许可、参数锁定原则，不能仅凭 Agent 自述或提示词授权。

Octop 业务 Run、Mayfly AgentOps Run 与 operation_job 分域，以关联 ID 贯通审计。中央业务任务调度不属于该 Job 引擎的默认职责，另行定义后才接入。

## 研发任务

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

## 验收

- 同幂等键同参复用，异参拒绝。
- 审批后改目标、参数或版本，以及执行前撤权，都不能执行失效计划。
- 提交后响应丢失、Worker 崩溃和租约失效可核对恢复，过期执行者不能覆盖结果。
- 已接受、执行完成、业务生效和未知在 UI/审计中分别表达。
- 部分成功、取消和补偿不误删存量账号或外部关系。
- 漂移修复只处理管理字段，先预览审批，持续失败会暂停。
- 快照、日志和异常遵守第十九章的数据分级及凭据约束。

------------------------------------------------------------------------

# M9：Application Maintenance

## 目标

在统一 Adapter 和 Job
基础上，实现应用健康、备份、恢复、重启、升级和下线维护。

## 功能分期

  能力           优先级   说明
  -------------- -------- ------------------------------
  HealthCheck    P1       第一阶段
  ConfigCheck    P1       第一阶段
  Backup         P2       复用数据库/文件能力
  Restore        P2       高风险审批
  Restart        P2       目标应用支持时开放
  Upgrade        P3       调用应用发布控制器
  Decommission   P3       撤销授权、保留数据、释放资源

## 研发任务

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

# 十、首批 Adapter 研发规格

## 10.1 Casdoor Adapter

### 可复用能力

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

## 10.2 Octop Adapter

### 可复用能力

-   Octop 实例登记和监控。
-   Octop HTTP API 检查。
-   远程业务用户只读读取。
-   Casdoor 用户与 Octop 用户人工身份关联。

### 需要 Octop 仓库同步开发

-   SSO User Preprovision API。
-   外部 Subject 绑定。
-   按实例实施准入模式；preprovision-only 拒绝未开通用户，authorized-JIT 先验证授权，存量用户按批准方案接管。
-   用户角色和权限更新 API。
-   用户禁用/恢复 API。
-   服务端管理凭据认证。
-   幂等和回读验证。

第一阶段只把已验证能力标为 supported。用户创建、角色写入、禁用等在 Octop
API 实际完成并通过测试前，类型支持未知时保持 unknown、实例验证保持 unverified；确认不支持时标为 unsupported，均不开放执行。

## 10.3 WeKnora Adapter

先核对目标部署版本 API：

-   用户管理。
-   知识库 / 知识空间。
-   用户访问授权。
-   文件和知识库关联。
-   访问状态回读。

未确认前不预设 API 路径，也不承诺原生用户组能力。

## 10.4 NocoBase Adapter

先确认集团实际使用的 NocoBase 版本、授权版本和插件接口：

-   用户。
-   角色。
-   ACL。
-   DataSource。
-   应用插件。
-   配置和维护。

集团统一部署一套 NocoBase，不意味着每个业务中心都重复部署 NocoBase。

------------------------------------------------------------------------

# 十一、前端菜单和页面任务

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

治理扩展页面按第十八章分期：资产与依赖、策略版本和生效状态、运行质量与用量、公共资源范围。扩展现有应用/任务详情关联入口，保留用户—专家—会话—Trace，不要求第一期一次交付全部页面。

------------------------------------------------------------------------

# 十二、统一研发任务清单与依赖

## P0：基线与设计冻结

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

## P1：Registry / Instance / Adapter

  ID      任务                                       依赖    产出
  ------- ------------------------------------------ ------- --------
  P1-01   Application Registry Entity / Repository   P0-03   后端
  P1-02   Application Registry API                   P1-01   API
  P1-03   Application Catalog UI                     P1-02   页面
  P1-04   Adapter Manifest / Registry                P0-05   后端
  P1-05   Capability Discovery                       P1-04   API
  P1-06   Generic Instance Entity / Binding          P1-01   后端
  P1-07   OctopInstance 兼容读取适配                 P1-06   兼容层
  P1-08   Instance UI / Health                       P1-06   页面

## P1B：最小 Job 内核（远端写入前置门禁）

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

## P2：Casdoor / Identity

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

## P3：Group / Template / Config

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

## P4：Job / Reconcile / Maintenance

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

## P5：应用扩展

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

## P6：智能体治理扩展（按需分片）

| ID | 任务 | 依赖 | 产出 |
| --- | --- | --- | --- |
| GOV-001 | 资产元数据、版本和依赖 | P1-06、源端读取契约 | 资产目录 |
| GOV-002 | 资产发布、影响分析与批准回退 | GOV-001、P3-03、P1-J08 | 发布证据 |
| GOV-003 | 模型/工具/代理授权策略 | P0-08、Runtime/Gateway 契约 | 版本策略 |
| GOV-004 | 下发、目标回读与漂移 | GOV-003、P1-J08、P4-07 | 生效矩阵 |
| GOV-005 | Langfuse 会话/Run/Job 关联与质量 | 现有 Trace、P1-07 | 可追溯指标 |
| GOV-006 | 用量归属、预算与告警 | GOV-005、计量契约 | 用量视图 |
| GOV-007 | 执行端配额与限额验证 | GOV-006、执行端能力 | 生效证据 |
| GOV-008 | 公共资源范围与知识治理 | P0-08、源端授权 | 资源治理 |
| GOV-009 | 运维 Agent/外部执行器受控接入 | P1-J08、代理授权 | 关联审计 |
| GOV-010 | 控制台、Job 与凭据恢复演练 | P1B、部署方案 | 演练证据 |

上述为目标任务，职责及验收见第十八、十九章，不代表当前分支已交付。

------------------------------------------------------------------------

# 十三、并行开发建议

## 不建议并行定义的模块

-   Application Registry 与 Instance Manager。
-   Adapter SDK 与 Template Engine。
-   IAM User 与 Casdoor Adapter。
-   最小 Job、审批计划和 Adapter 结果契约；冻结后可并行实现持久层、Executor 和 UI。
-   Casdoor 新服务模型与 Octop 旧 Casdoor 模型迁移。

## 可以并行的模块

基础契约冻结后，可以并行：

-   Application Registry 后端与前端。
-   Adapter SDK 与 Generic Demo Adapter。
-   Octop Provisioning API 与 Mayfly IAM 模型。
-   Casdoor Adapter 只读契约测试与用户管理 UI。
-   Template Editor UI 与后端 Schema 校验器。

------------------------------------------------------------------------

# 十四、测试与质量门禁

## 14.1 后端

-   Domain 单元测试。
-   Application 用例测试。
-   Repository 测试。
-   Adapter 契约测试。
-   API 权限测试。
-   Migration 幂等测试。
-   并发和锁测试。
-   失败、超时、未知结果测试。

## 14.2 前端

-   Vitest 组件测试。
-   API 参数契约测试。
-   i18n Key 检查。
-   表单校验。
-   页面权限测试。
-   任务状态刷新。
-   多实例切换上下文。
-   重复点击和慢请求测试。

## 14.3 必须验收的安全场景

  编号     场景                          预期
  -------- ----------------------------- ------------------------
  SEC-01   普通用户读取 Secret           不返回
  SEC-02   前端伪造 instance_id          服务端拒绝
  SEC-03   读取/管理未授权业务中心的非公共资源   拒绝；公共资源按公共授权验证
  SEC-04   不符合实例准入模式或无授权用户登录   拒绝，存量迁移按批准方案处理
  SEC-05   模板执行 unsupported Action   拒绝
  SEC-06   重复提交用户创建              幂等
  SEC-07   远端写入超时                  UNKNOWN_RESULT，先核对
  SEC-08   组成员撤销                    只撤销本系统管理的授权
  SEC-09   模板覆盖 protected field      拒绝
  SEC-10   Casdoor 目录读取不完整        保留旧快照，不标记删除

新增执行与治理验收：

| 编号 | 场景 | 预期 |
| --- | --- | --- |
| SEC-11 | 审批后改目标、参数、模板或策略 | 旧计划失效，重新预览审批 |
| SEC-12 | 排队期间撤权或凭据失效 | 执行前拒绝并记录 |
| SEC-13 | 同幂等键携带不同参数 | 拒绝且保留原请求 |
| SEC-14 | 共用登录应用但只授权一个实例 | 直接访问未授权实例也被目标端拒绝 |
| SEC-15 | 跨组织访问公共能力和公共单据 | 按公共授权可用，保留原身份 |
| SEC-16 | 多组同优先级冲突或突破强制限制 | 确定性拒绝并说明来源 |
| SEC-17 | 只读凭据调用类型支持的写 Action | 拒绝，不因声明支持而扩权 |
| SEC-18 | 一般审计账号读取正文或敏感快照 | 独立授权、脱敏且不泄漏凭据 |
| RUN-01 | 远端已提交但响应超时 | UNKNOWN，先回读 |
| RUN-02 | Worker 崩溃、租约过期及旧执行者回写 | 可恢复，旧执行者不能覆盖结果 |
| RUN-03 | 取消/补偿涉及存量账号和外部关系 | 停后续派发，保护非本任务创建关系 |
| RUN-04 | 执行完成但业务未生效 | 分别显示执行与验证状态 |
| GOV-01 | 策略下发后回读版本不符 | 标明未生效范围及差异 |
| GOV-02 | Trace 缺失、延迟、采样或无权限 | 明示覆盖与未知，不伪造零 |
| GOV-03 | 用量、估算与账单对照 | 保留口径、定价版本和差异 |
| GOV-04 | Mayfly 故障与恢复 | 业务独立运行，管理变更暂停并恢复核对 |
| GOV-05 | 人工修改或修复反复失败 | 只比较管理字段，暂停/告警且节流 |

## 14.4 Definition of Done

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
-   写能力通过最小 Job 门禁、固定计划和执行前授权测试。
-   明确字段真源、管理权、公共/受限作用域及目标端执行方。
-   已生效有目标端回读证据，指标有来源、时间窗和缺失口径。
-   凭据、正文、快照和审计的分级与留存通过验证。

页面能打开或 HTTP 返回 200 不代表模块验收通过。

------------------------------------------------------------------------

# 十五、Migration 与代码变更约束

当前基线：

``` go
const Version = "v1.12.3"
```

当前批次：

`server/migration/migrations/v1_12/v1_12_3.go`

必须遵守指定分支 `AGENTS.md`：

1.  先读取当前 Version。
2.  Version 未提升时，新迁移以新 ID 追加到当前版本已有批次；当前为 `v1_12_3.go`、前缀 `v1.12.3-`。
3.  已发布迁移的 ID、顺序和定义不得修改；追加新迁移与修改历史定义分开。不能因已有迁移发布就自行推导下一版本。确需开新版本时，先修改 Version，再按新值建目录与批次。
4.  同一批次迁移统一收口。
5.  迁移按 ID 查重，保持幂等。
6.  历史 ID 和顺序不可修改。
7.  Casdoor 旧目录迁移必须保留旧 ID、快照和 Octop 实例关联。

正式实施前必须检查实际数据库表、索引、历史 Migration
和已有数据，再确定迁移语句。

------------------------------------------------------------------------

# 十六、第一期交付边界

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

# 十七、最终模块实施顺序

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

# 十八、智能体治理范围与运行时协作

## 18.1 资产与发布治理

登记专家定义与部署、Prompt 版本、技能包、MCP 工具、连接器、知识源和 Business UI Plugin 的元数据：稳定源标识、所属系统、维护人、共享范围、版本、依赖、审批及发布状态。

源内容和业务事实继续保存在原系统。Mayfly 提供引用、管理证据和影响分析，回答谁维护、谁可使用、哪些实例/专家依赖。发布固定依赖版本；安装、回退和删除只在源端支持且可回读时开放。可见资产不自动代表有发布管理权。

## 18.2 模型、工具与代理授权策略

策略覆盖模型准入、工具读写风险、数据外发范围、人工确认、服务身份、代理授权和急停。Mayfly 管版本、审批、发布与核对，Runtime/Gateway 在实际调用时强制执行。

分发记录 desired_version、dispatched_version、observed_version、目标范围、时间、验证和错误证据；部分失败不能标全量生效，版本冲突与过期结论进入待核对。

员工、业务 Agent、Mayfly 运维 Agent 和外部执行器分别识别。代理权限由服务端校验，不能用管理凭据或 Agent 自述扩权；提案、审批、执行、复核保留不同主体身份链。

## 18.3 运行质量与可观测性

复用 Octop 用户/专家/会话与 Langfuse Trace/Observation 查询，关联业务 request/run/trace、实例、用户、专家、模型、工具及管理 job_id。基础设施健康和业务成功分别表达。

展示成功率、错误分类、时延、Token、工具结果、质量反馈及评测引用。每项明确来源、时间窗、分母、去重、延迟、采样和覆盖；缺失、无权限和故障不能变为零。质量结论有评测集/规则/结果版本依据，不能用模型自评直接代替业务质量。

会话数、轮次、消息数、Trace、登录 Session 和活跃用户分别定义；现存专家数不等于历史累计创建量。

## 18.4 用量与预算

先做可靠计量、主体/应用/实例归属、预算和告警，再接执行端配额。Token、估算成本、实际账单分别展示；估算记录模型、定价版本、币种和时间，不冒充结算费用。

共享模型、知识与公共服务定义去重和分摊，跨实例采集不能重复累计。限额由 Runtime/Gateway 执行并回报版本；无强制执行能力时仅开放预算/告警，不能宣称硬配额生效。

## 18.5 知识与公共资源

对知识源/空间、公共智能体、公共插件及公共单据登记维护责任、共享范围、允许动作、来源、留存和删除规则。公共资源沿用跨组织共享，受限知识执行真实授权，不以默认知识库选择代替权限。

公共使用与内容管理分别授权；删除、禁用或回退前列出依赖，经源端执行和回读，不能仅删除 Mayfly 引用就声称资源已撤销。

## 18.6 自动化治理接入

保留运维 Profile 的诊断、受控执行和审查职责。外部 DSH/Codex 等通过独立服务身份及授权契约接入，写动作进入 Job。急停声明派发、实例、动作或执行器范围；停止派发不等于远端已接受任务被取消。

这些治理域可扩展 Registry、Instance、Template、Job 和观测页面，不要求第一期建设六套独立系统；开放范围由真实接口和生效证据决定。

------------------------------------------------------------------------

# 十九、治理数据、凭据与控制台可靠性

## 19.1 数据分级与留存

- 地址、资源引用、状态和聚合指标按管理元数据授权。
- 参数、配置差异、输出与异常按字段白名单保存、写入前脱敏；parameters_snapshot/state_json 不能整包透存源对象。
- 聊天正文、Prompt、工具参数/结果按独立权限按需读取，默认不集中持久化、全文检索或批量导出。
- 员工资料仅保存必要字段；快照、执行证据、审计分别配置保留与清理策略，必要审计证据和正文删除分别处理。
- 审计保留申请人、审批人、执行服务、代理链、版本、目标、脱敏差异、执行/验证结果及关联 ID；一般审计权限不自动获得正文读取权。

## 19.2 凭据生命周期

复用现有加密底座，Secret Reference 绑定目标、用途、作用域和可使用主体。连接配置权限与使用高权限凭据执行 Action 的权限分别检查。

轮换、撤销、作用域变化更新 revision 并使关联验证失效，执行前重新授权解析。明文不进入 GET、模板、计划、快照、日志或错误回显。恢复方案同时覆盖密文和加密密钥，不能仅备份数据库。

通用 REST/脚本 Adapter 限制目标、认证范围和注册 Action，禁止任意地址/脚本绕过实例授权及执行保护。

## 19.3 故障隔离与恢复

Mayfly 故障时，已有业务请求由 Casdoor、Octop、Gateway 等按既有生效策略独立处理，新的管理变更暂停；目标系统本身故障不由此承诺可用。

恢复扫描持久 Job、过期租约及 UNKNOWN，先核对再继续；策略显示最后成功时间、版本和 stale 状态。补充 Job/证据备份、凭据恢复与管理端告警，按实际部署验证恢复时间和可接受数据丢失范围，不预设已达到某个 SLA。

按实例/Adapter 限制并发和失败重试，一套源系统故障不能耗尽其他实例执行资源。演练覆盖进程重启、数据库恢复、凭据不可用与源端持续超时。

## 19.4 产品成效与验收证据

衡量接入完整度、能力验证覆盖、从会话到根因的追溯、变更闭环率、UNKNOWN 待核对时长、策略生效覆盖和管理员跨系统切换负担。

基线、目标及口径来自试点；不以菜单数量或无数据支撑的改善比例作为成效。验收关联部署版本、目标实例、普通受权账号、负向用例及脱敏证据。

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

**文档结论：** 以指定分支的 Casdoor 服务目录、Octop 运维和业务观测为基础，建设集团智能体平台的资源、应用生命周期与治理控制台。只读接入先行，最小 Job、授权、固定计划审批和回读恢复先于首个写入交付，再扩展身份开通、模板、持续收敛和智能体治理。写能力以真实 API、执行前授权、目标端生效证据和负向测试验收；业务运行及实时策略执行继续由目标应用和 Gateway 承担。
