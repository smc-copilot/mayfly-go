# WeKnora 产品与运维 Wiki

本文供 Mayfly WeKnora 模块的页面设计、字段说明和运维操作参考，覆盖用户、用户空间、知识库、智能体检索，以及实例和 Langfuse 的接入边界。Mayfly 的实施范围见 [实施规划](2026-12-01-implementation-proposal.md)。

资料核查日期为 2026 年 12 月 1 日。官方最新正式版为 [v0.9.1](https://github.com/Tencent/WeKnora/releases/tag/v0.9.1)，对应提交 `71c32af9273482e0dad013d0e3bea2f4d719516c`。产品文档参考 main 快照 `a33076802b6932168a515c6e3ee0332d7b55e7e4`；预开户、认证路由、Langfuse 环境配置四个关键源码文件已与 v0.9.1 比对一致。实际接入仍需登记现场版本和能力。

## 用户与资源关系

WeKnora 是以知识检索增强生成和智能体为核心的知识平台。实例指一套部署；User 指登录账号；Tenant 对应界面里的工作空间，也是资源和权限隔离边界。一个用户可加入多个空间，在不同空间拥有不同角色。知识库、模型、智能体和会话都在空间上下文中使用。Organization 用于多个空间之间协作和共享，不能直接等同 Casdoor 组织。[官方概念与认证文档](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/01-tenant-auth.md)

```mermaid
flowchart LR
    C[Casdoor 用户] --> M[Mayfly 预开户映射]
    M --> U[WeKnora User]
    U --> P[个人空间 Tenant]
    U --> T[其他成员空间]
    P --> K[知识库与知识条目]
    P --> A[智能体]
    A --> K
    P --> S[模型与存储配置]
```

Mayfly 页面应同时携带实例 ID、空间 ID 和资源 ID。相同名称不表示同一账号、空间或知识库；WeKnora 空间 ID 与 Mayfly 实例 ID、Casdoor 组织 ID 分别展示。所有 uint64 类型的上游 ID 在浏览器和跨系统接口中按十进制字符串传递，避免 JavaScript 数字精度丢失。

## 用户管理

### 账号与登录

用户支持密码登录和 OIDC。管理员可以在关闭公开注册的实例上预创建账号，账号创建与首次 OIDC 登录是两个独立步骤。

- 公开注册：`POST /api/v1/auth/register`。
- 密码登录：`POST /api/v1/auth/login`。
- 登录身份：`GET /api/v1/auth/me`。
- OIDC 入口：`GET /api/v1/auth/oidc/start`，由 WeKnora 处理跳转和回调。
- 管理员预开户：`POST /api/v1/system/admin/users/create`。

登录相关接口及响应以 [认证 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-auth.md) 为准。

### 管理员预开户

请求提供 `username` 和 `email`；省略或使用 null 密码时由上游生成随机密码。用户名要求 2–50 字符。新增返回 HTTP 201；完整相同的用户名和邮箱已存在时返回 200；冲突返回 409。响应是原始 `{user, generated_password?}` 对象，不是统一 data 包装。只有系统管理员用户会话可调用，平台 API Key 无权调用。Mayfly 应丢弃上游一次性密码，保留账号 ID 和初始化结果。[系统 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-system.md)

上游顺序重试可以返回已有用户，但并发创建仍可能发生竞争并返回 500。因此 Mayfly 需要按来源用户和实例串行处理，并对请求超时执行查回核对。[用户服务实现](https://github.com/Tencent/WeKnora/blob/71c32af9273482e0dad013d0e3bea2f4d719516c/internal/application/service/user.go)

### Casdoor 身份与 OIDC 匹配

当前 OIDC 登录会校验相应令牌或通过 UserInfo 获取身份，然后按邮箱匹配本地用户；找不到时自动开户。邮箱相同不是 Mayfly 已证明两个来源身份一致的充分条件。预开户前应核实来源组织、用户标识、启用状态、应用准入和受控邮箱，发生账号碰撞时停止自动关联。[OIDC 登录实现](https://github.com/Tencent/WeKnora/blob/71c32af9273482e0dad013d0e3bea2f4d719516c/internal/application/service/user.go)

预创建账号不会自动获得 OIDC 首次自动开户路径设置的登录偏好，丢弃随机密码也不等同禁用本地密码登录。若业务要求强制只经 Casdoor 登录，需要另行确认部署和产品支持，不在页面上误报“已强制 SSO”。

### 用户页面参考

建议展示来源服务、来源组织、Casdoor 用户名和对象标识、邮箱、来源数据时间、WeKnora 用户 ID、个人空间 ID、预开户状态和最近结果。操作包括选择用户、预检、执行预开户、核对结果和重试。已有账号待确认、来源信息失效、凭据过期、空间待核验应分别显示。

## 用户空间

### 个人空间和成员空间

`auth.default_tenant_mode=create_personal` 时，新用户随开户获得个人空间；`tenantless` 时账号创建后等待加入空间。该策略作用于实例，新建账号接口没有按请求指定策略的字段。默认存储配额也由部署策略决定，已存在空间不会自动采用新的默认配额。[平台管理文档](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/20-platform-admin.md)

本次 Mayfly 已确认采用个人空间。页面应分别显示“账号已创建”和“个人空间已核验”；如果现场采用 tenantless，应提示前置条件不符，由管理员在上游调整策略。

### 角色与权限

空间包含 Owner、Admin、Contributor、Viewer 四种角色。Contributor 可以创建知识库和智能体，修改资源还受创建者或共享授权限制。系统管理员管部署控制面，不自动拥有全部空间的内容权限；跨空间访问另受用户属性和部署开关约束。前端按钮仅表示可用入口，后端仍须校验权限。[角色与权限参考](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/01-tenant-auth.md)

### 空间接口与页面参考

- `GET /api/v1/tenants` 列出当前凭据可访问的空间。
- `GET /api/v1/tenants/all` 获取空间目录，需要相应跨空间权限或平台能力。
- `GET /api/v1/tenants/:id` 获取空间元数据。
- `GET /api/v1/tenants/:id/members` 获取成员；添加和修改成员另需授权。

访问 `:id` 不代表已经切换空间。JWT 与 API Key 对空间选择有不同限制，`X-Tenant-ID` 不能被用来绕过授权。空间目录 API 与空间内容 API 的凭据能力也不同。[空间 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-tenant.md)

页面可展示空间 ID、名称、状态、容量与使用量、数据时间、关联预开户用户和访问能力。只有账号响应中的 tenant_id 时，标记“归属空间 ID”，不能把它解释为全部成员关系。

## 知识库

### 知识库与知识条目

知识库支持 document、faq、wiki 类型。知识条目承载文件、网页、手写内容等资料；知识库配置解析、分块、嵌入、索引和存储。普通文档库也可启用 Wiki 索引。向量库绑定创建后不能直接更换，页面应区分可编辑配置与固定绑定。[知识库产品文档](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/02-knowledge-base.md)

基本操作入口包括：`GET/POST /api/v1/knowledge-bases`、`GET /api/v1/knowledge-bases/:id`，以及知识条目的上传、列表、详情和重解析接口。不要将列表返回条数当成实例总数，也不要把知识条目 ID 当作分块 ID。[知识 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-knowledge.md)

### 入库与可检索状态

资料经过上传、解析、分块、索引及可选富化步骤。`parse_status` 包含 pending、processing、finalizing、completed、failed、deleting；摘要和 Wiki 还有各自进度。分块的索引失败也可能与资料解析结果不同。页面应分别呈现解析、索引、Wiki 状态，避免把“上传完成”或单一 completed 标签解释为所有处理成功。[知识处理流程](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/02-knowledge-base.md)

建议字段为：空间、知识库 ID/名称/类型、创建者、资料数、分块数、处理中数量、模型引用、索引配置、共享范围。详情再展示资料的来源、处理阶段、错误和更新时间。计数获取失败显示不可用，不能显示为零。

## 智能体与检索

### 检索和问答的区别

直接知识检索返回候选资料及分数；快速问答基于检索结果生成回答；智能推理可能多轮检索并调用工具。智能体配置还包含模型、知识库选择和工具范围，能读到智能体元数据不表示能执行其全部工具。[智能体产品文档](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/07-agent.md)

- `POST /api/v1/knowledge-search`：无会话检索，适合召回验证。
- `POST /api/v1/sessions`：创建会话。
- `POST /api/v1/knowledge-chat/:session_id`：知识问答。
- `POST /api/v1/agent-chat/:session_id`：智能体对话，按 SSE 消费事件。
- `POST /api/v1/sessions/:session_id/stop`：停止当前生成。

检索能力为 `retrieve`，聊天能力为 `chat`。调用检索时应明确知识库范围；传入知识库 ID 和知识条目 ID 时，范围可能合并，不能误认为始终取交集。[聊天与检索 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-chat.md)

### 智能体页面参考

智能体目录使用 `GET /api/v1/agents` 和详情接口；工具目录使用 `GET /api/v1/agents/tools`。目录读取与管理分别有不同能力要求。[智能体 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-agent-mcp.md)

页面参考可分为“智能体配置”和“检索验证”：前者展示模式、模型引用、知识库范围和可用工具；后者展示问题、召回条目、来源、分数、耗时及错误。真正执行问答会使用模型额度并可能触发工具，需单独规划执行授权。本期以 wiki 指引和进入原生产品为主，不自动执行用户智能体。

## 实例运维

### 部署形态

标准部署可使用 Docker Compose 或 Helm，典型依赖包含数据库、Redis/Asynq、DocReader、向量检索和对象存储；具体引擎以现场配置为准。Lite 使用 SQLite 和内存队列，不能将标准部署的 Redis 队列检查套用到 Lite。[安装与部署](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/01-getting-started/02-installation.md)

实例登记建议包含编码、名称、环境、部署模式、管理 API 地址、产品访问地址、关联 Mayfly 主机、预期版本和实测版本。凭据按用途配置，页面只显示是否配置、权限检查结果和检查时间。

### 运行状态

`GET /health` 是无需认证的存活探针，不检查数据库或 Redis。只能据此报告进程 HTTP 可达，不能报告整套服务健康。请求响应中的 `X-Request-ID` 可用于关联应用日志。[健康与观测文档](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/16-observability.md)

进一步通过 `/api/v1/system/info` 核对版本、引擎和 uptime；通过 `/api/v1/system/capabilities` 判断部署支持的入口；解析器、对象存储、平台队列分别调用其授权接口。结果至少区分正常、异常、未配置、无权限、不支持、检查失败和数据过期。不同探测分别记录时间，不能将旧数据展示成当前结果。[系统 API](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/04-api/02-api-system.md)

### 维护顺序

故障排查先检查入口和版本，再定位解析、队列、检索引擎或存储，最后检查模型及追踪。升级前应由部署负责人备份数据库、原始资料、相关索引配置和密钥；WeKnora 的 `SYSTEM_AES_KEY` 必须妥善保留，错误轮换可能导致已有凭据无法解密。本期 Mayfly 记录外部运维结果，不直接执行升级和服务启停。[部署配置说明](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/01-getting-started/04-configuration.md)

## Langfuse

### 配置和生效

WeKnora 原生使用 OTLP/HTTP 上报 Langfuse，目标为 `<LANGFUSE_HOST>/api/public/otel/v1/traces`。主要环境变量为 `LANGFUSE_ENABLED`、`LANGFUSE_HOST`、`LANGFUSE_PUBLIC_KEY`、`LANGFUSE_SECRET_KEY`、`LANGFUSE_ENVIRONMENT`、`LANGFUSE_RELEASE`。这些变量属于 WeKnora 运行进程；只在 Mayfly 中保存不会改变远端进程配置。[Langfuse 配置源码](https://github.com/Tencent/WeKnora/blob/71c32af9273482e0dad013d0e3bea2f4d719516c/internal/tracing/langfuse/config.go)

本期建议操作流程为：在 Mayfly 登记并校验连接；生成带变量占位符的部署指引；由部署负责人将密钥注入 WeKnora 并按实际部署方式重建容器或重启服务；在 WeKnora 发起一次受控请求，再检查上报。Compose 对 app 服务已提供这些变量的映射。[官方 Compose 配置](https://github.com/Tencent/WeKnora/blob/71c32af9273482e0dad013d0e3bea2f4d719516c/docker-compose.yml)

### 校验层次

1. Mayfly 到 Langfuse：网络、凭据和项目匹配。
2. 远端配置：部署负责人确认实际 WeKnora 进程已加载期望变量和版本。
3. 业务追踪：指定实例的一次测试请求产生可对应的追踪记录。

读取连接通过不等于 OTLP 写入通过，Mayfly 网络可达也不等于 WeKnora 容器网络可达。Langfuse API 使用项目公钥、私钥进行 Basic Auth，读协议须按版本选择；部分读取接口存在延迟，追踪尚未出现时先保留待验证状态。[Langfuse 官方 API](https://api.reference.langfuse.com/index.md)

页面建议展示连接校验状态、实际项目 ID、期望环境、部署确认状态、业务追踪验证时间及证据。追踪可能含问题、回答和模型调用内容，首期只显示必要元数据和受控跳转，不集中采集正文。[WeKnora 可观测性说明](https://github.com/Tencent/WeKnora/blob/a33076802b6932168a515c6e3ee0332d7b55e7e4/website-docs/03-features/16-observability.md)

## 页面文案建议

- “实例在线”：限定为 HTTP 存活探测通过；综合结果用“运行检查”。
- “账号已创建”：已取得上游用户 ID，个人空间另行核验。
- “已初始化”：来源、目标账号和个人空间检查全部通过。
- “Langfuse 连接通过”：只说明管理端连接和项目检查通过。
- “追踪已验证”：已有对应实例和测试请求的追踪证据。
- “无权限”和“当前版本不支持”：与“服务异常”分别呈现。

本次 wiki 为文档交付。嵌入 Mayfly 页面的说明、按钮和状态文本在后续实施时全部使用中英文 i18n。
