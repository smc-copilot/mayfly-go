# Mayfly 的 WeKnora 实例管理页签实施计划

目标是在实例详情展示该套 WeKnora 的注册用户、工作空间，以及选中空间的成员和智能体。第一期按只读目录设计。技术栈沿用 Go、Gin、Vue 3、Element Plus 与现有 WeKnora API 客户端。

## 一、产品接口与证据

以下为 WeKnora 上游 GET 接口，路径均相对于 `/api/v1`。核对了现场服务器的产品源码快照 `d9436aa9c`、官方版本源码、实例 1 的既有接入记录和用户提供的产品页面。源码快照不能证明运行中的镜像版本。现场匿名请求用户、空间和智能体接口均返回 401，Swagger 地址返回前端 HTML。先前实例接入已通过空间目录检查，平台 Key 访问系统用户接口曾返回 403。本轮未用管理员会话读取人员名单，当前实例 Key 的成员和智能体能力待联调。

| 对象 | 查询及返回 | 凭据与产品语义 |
| --- | --- | --- |
| 注册用户 | `/system/admin/users?offset=0&limit=50`，上限 200。直接返回 `users, offset, limit, has_more`，无总数。 | 系统管理员用户 JWT。含启用及停用账号，字段包括用户名、邮箱、系统管理员标记、状态及创建时间。其 `tenant_id` 是主空间，不能由此推断所有成员关系。 |
| 实例空间目录 | `/tenants/search` 接收 `keyword, tenant_id, page, page_size`。返回 `data.items, total, page, page_size`，每页最多 100。 | 实例已有平台 Key 使用 `system_tenants_read`。这是跨空间目录，现有 Mayfly 登记检查已使用相同接口。 |
| 选中空间的成员 | `/tenants/{tenantId}/members` 接收 `q, page, page_size`，每页最多 100。返回 `data.members, total, page, page_size`。 | 使用实例平台 Key 时需成员能力 `manage_members`，并以同一 ID 设置 `X-Tenant-ID`。成员行有用户 ID、用户名、邮箱、空间角色、成员状态与加入时间。上游可能只返回用户 ID、缺少用户名或邮箱，应保留该行。 |
| 选中空间的智能体 | `/agents` 从认证上下文取得空间，返回 `data[]` 与 `disabled_own_agent_ids`。本接口没有服务端分页。 | 平台 Key 指定 `X-Tenant-ID`，推荐最小能力 `read_agents`。目录含本空间自建和产品内置智能体。组织分享给此空间的外部智能体是另一种清单。 |

**用户搜索存在版本差异。** 现场源码快照的 `ListUsers` 仅读取 offset 和 limit，截图也标注当前页筛选。官方 v0.9.1 的处理器读取 q 并按用户名或邮箱过滤。Mayfly 现有 `FindUsers` 用于开户查重，其多次查找和精确匹配不适合作为浏览接口。第一期采用当前页筛选和上一页／下一页，避免虚构总数或把局部结果呈现为全局搜索。如需全局搜索，先在部署版本用已知位于另一页的用户和不可能命中的关键词分别验真。

依据：[用户与空间路由](https://github.com/Tencent/WeKnora/blob/d9436aa9cbd0e1a8d03a6b682445bde7acfaad6f/internal/router/routes_auth_tenant.go)、[空间成员处理器](https://github.com/Tencent/WeKnora/blob/d9436aa9cbd0e1a8d03a6b682445bde7acfaad6f/internal/handler/tenant_member.go)、[智能体路由](https://github.com/Tencent/WeKnora/blob/v0.9.1/internal/router/routes_agent.go)、[现场对照源码](https://github.com/Tencent/WeKnora/blob/d9436aa9cbd0e1a8d03a6b682445bde7acfaad6f/internal/handler/system.go)、[v0.9.1 用户处理器](https://github.com/Tencent/WeKnora/blob/v0.9.1/internal/handler/system.go)。

## 二、页面与权限

在现有 `InstanceDetail.vue` 中加两个同级懒加载页签，沿用现有 Casdoor 开户页的用途。两个新页签直接读 WeKnora，即使某个用户从未通过 Mayfly 开户也可被列出。只读查询与 Casdoor/OIDC 核验独立。

- **注册用户**展示用户名、邮箱、平台角色、账号状态、注册时间。访问时输入一次当前 WeKnora 系统管理员 Access Token，建议仅在该页签激活期间保存在组件内存，翻页复用。退出页签、切换实例、注销或凭据失效均清除；请求体和凭据不进日志。
- **空间**指当前实例的空间目录。列表显示 ID、名称和状态，支持名称搜索、ID 筛选和翻页。点击某一行再打开详情抽屉，分「成员」「智能体」。一次只加载可见的面板，不在空间列表逐行查询人数或智能体数。
- 成员表展示用户名、邮箱、空间角色、成员状态、加入时间。智能体表展示名称、内置／自建、创建者和更新时间，只向浏览器返回目录字段。内置 ID 可能跨空间重复，行键与请求结果都绑定实例和空间。若显示禁用标志，文案限于该空间会话选择器中的可用性。
- 空间浏览沿用服务器端保存的实例平台 Key，按实际授权分别加载。成员接口允许的最小命名能力 `manage_members` 同时可用于写操作，Mayfly 本期仅封装 GET；若部署方不授予，则单独提示该面板缺少权限。成员或智能体能力不作为实例登记的必填条件。

## 三、实施顺序与验收

1. **建立实例 1 的接口基线。** 用已有授权的测试操作员核对部署版本、四个请求的状态和返回字段。挑两个允许查看且内容可区分的空间，验证成员路径和智能体空间头；记录通过、无权限或版本不支持，联调记录不含 Token、邮箱或智能体配置。用户搜索按上节方法确定能力。
2. **交付注册用户页。** 在 `server/internal/weknora/domain/integration/` 建只读目录 DTO；在 `infra/remote/` 复用分页请求和 UserInfo 字段投影，新增平台角色和注册时间。在 `application/` 复用 authorizedInstance 与启用状态检查。在 `api/api.go` 新增 `POST /weknora/instances/:id/registered-users/query`，请求体带分页和短期 Token，上游仍为 GET。与现有 Casdoor `/users` 路由并存。前端通过 `views/weknora/api.ts` 接入独立 RegisteredUsersPanel，接通中英文 i18n。
3. **交付空间目录和详情。** 在同一后端分层增加相对于实例路径的 `GET /spaces`、`GET /spaces/:tenantId/members`、`GET /spaces/:tenantId/agents`。目标服务由实例记录决定。由后端从一个经校验的空间 ID 构造路径和请求头，智能体响应仅投影目录字段。前端增加 SpacesPanel 和空间详情抽屉，切换空间立即清空旧结果，忽略迟到响应。区分有效空列表、权限不足、凭据过期、接口不支持及上游异常。智能体结果使用现有请求大小限制，超限给出明确反馈。
4. **授权随各页签一起交付。** 为注册用户、空间目录、空间成员和空间智能体设置独立读取权限。每个后端入口执行实例资源 ACL，前端按权限显示子面板。权限资源按实施时 `server/internal/pkg/config/app.go` 的 Version 幂等追加到当前迁移批次。只读目录实时查询，无需新建用户、成员、空间或智能体镜像表。
5. **回归与实例验收。** 后端用两种用户分页响应、有／无相应 Key 能力、跨实例 ACL、空间头与路径一致性及智能体字段白名单做针对性测试。前端覆盖翻页、合法空结果、切页清除 Token、只授权一个子面板、快速从空间 A 切换到 B 后 A 响应迟到。运行 `cd server && go test ./internal/weknora/...`，在 frontend 运行 `pnpm exec vitest run src/views/weknora` 及 `pnpm build`。最后对照原生产品的注册用户页和两个空间：抽查同一用户的角色与状态、同一空间的成员和智能体；验证现有 Casdoor 预开户仍能使用。

验收以四类清单能正确浏览、权限提示准确、翻页和切换空间结果归属正确为准。截图中的创建、改角色、重置密码和停用属于写操作，留待另行定义需求。
