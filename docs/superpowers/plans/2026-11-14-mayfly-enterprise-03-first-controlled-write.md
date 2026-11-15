# First Controlled Write Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 完成一个安全可撤销且可回读的实例授权闭环。

**Architecture:** 消费[总计划的共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)，沿现有模块化单体分层；远端写入保持 P1B 门禁。

**Tech Stack:** Go、Gin、GORM、IOC；Vue 3、TypeScript、Vite、Element Plus、Pinia、i18n。

**Spec:** [模块 PRD](../../../prd/Mayfly-go-应用运维模块PRD与研发任务拆分-V1.0.md)；[总体架构](../../Mayfly-go-二开基线分析与总体技术架构-V1.0.md)。

## Global Constraints

- 后端 `api → application → domain → infra`；错误必须处理，application/domain/infra 不使用 `biz.ErrIsNil`。
- 前端所有展示文本用 i18n，所有请求通过现有 `common/Api`；前端权限控件不能替代服务端授权。
- 实施时先读 `server/internal/pkg/config/app.go` 的 Version；未改版本时只追加该版本已有迁移批次的新 ID；历史定义、ID 和顺序不改，每条迁移自身幂等，删列前回填。修改 `pkg/` 或 `common/` 公共接口确需时先询问，不作为本计划当前阻塞。
- 所有业务远端写入须通过 P1-J08 和真实目标认证、作用域、写入/回读及撤销契约；为获取该契约证据所需的副作用验证，只能在已明确授权的隔离环境/实例范围单独执行，不能由业务写开关绕过门禁；实例/Action 写开关默认关闭。普通受权和无权账号均验收。未验证目标保持关闭。
- 首期固定服务端操作定义；不依赖完整模板编辑器。用户、组、配置、策略及运维写入均通过 Job；Plan 固定参数版本且执行前重验。
- 计划中的路径、接口、测试和命令均为未来任务；除标注现有参考外均为拟新增或拟修改，测试/构建未在本次运行。真实目标写验收须另按实施环境规定授权，并使用隔离试点，不属于常规自动测试。

## Review Focus

- 凭据范围变化后旧能力错误地保持 ready：计划 01 Task 3 的 `TestCapabilityRevisionStale`。
- 已审批计划在排队期间撤权或被改参：计划 02 Task 3 的 `TestPlanApprovalRevalidation`。
- 远端已接受但响应丢失、租约过期或旧 worker 回写：计划 02 Task 4 的 `TestUnknownAndLeaseFencing`。
- 共用登录应用的未授权实例或跨组织公共资源被错误处理：计划 03 Task 1 的 `TestGrantScopeAndPublicUse`。
- 多组同优先级冲突或失败后误删外部关系：计划 04 Task 1/3 的 `TestRemainingGrantSources` 与 `TestConfigConflictDeterministic`。

---
## 文件与依赖说明

所有下列 Create 为拟新增；Modify 为拟修改的已存在文件，实际有无必要由测试决定。路径相对仓库根目录；迁移文件仅是当前版本示例，实施时重新读取 Version。Task 1 的真实 Grant 模型/接线及 Task 2 的选点与契约准备，在 P0、01 必要只读/类型契约后即可与 02 内核并行；Task 2 的 Adapter 编译接入依赖 02 Task 2，不依赖 P1-J08。02 的 P1-J07 + Task 1/2 证据构成 P1-J08；Task 3 的业务写入必须先通过 P1-J08。P5/P6 按需后置。

### Task 1: 身份和 Grant 作用域

**Files:**
- Create: `server/internal/appops/domain/entity/identity.go`
- Create: `server/internal/appops/application/grant.go`
- Create: `server/internal/appops/domain/repository/identity.go`
- Create: `server/internal/appops/infra/persistence/identity.go`
- Create: `server/internal/appops/api/identity.go`
- Modify: `server/migration/migrations/v1_12/v1_12_3.go`
- Test: `server/internal/appops/application/grant_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `GrantService.Authorize(ctx context.Context, subject SubjectRef, target TargetRef, action ActionCode) (bool, error)；AuthorizeInstance(ctx context.Context, subject SubjectRef, ref InstanceRef, action ActionCode) (bool, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestGrantScopeAndPublicUse：员工、组、服务主体类型分别核对；应用、实例、资源目标与 resource_scope 不得混淆；跨组织公共使用允许但管理拒绝，未授权实例及伪造目标拒绝；实例便捷入口结果与通用入口一致；稳定 issuer/subject 不按邮箱合并`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：迁移创建 iam_user、iam_external_identity、app_user_binding、app_access_grant；issuer+subject 唯一，Grant 的来源、目标、动作及 revision 建约束；保存 Grant 来源、管理方、revision、有效期和动作；字段按 HR/Casdoor/目标端真源处理，保留真实组织；由服务端解析主体与资源、动作和作用域，使用授权不推导管理权，拒绝代理扩权。
- [ ] 再运行 `go test ./internal/appops/application`，预期相关测试通过；普通用户实例和公共资源正负权限可追溯。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

Task 1 的本地身份/Grant 模型与接线不依赖 P1-J08，可与 02 内核并行；写授权关系的业务派发仍须 P1-J08。

### Task 2: 目标场景选点与契约

**Files:**
- Create: `server/internal/appops/infra/adapters/authorization.go`
- Modify: `server/internal/casdoor/application/services.go`
- Test: `server/internal/appops/infra/adapters/authorization_contract_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `AuthorizationAdapter 实现总计划 Adapter.Execute/Verify`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestAuthorizationContract：认证作用域不足拒绝，重复请求安全，远端写入与回读一致，可安全撤销指定关系`。
- [ ] 在 `server` 运行 `go test ./internal/appops/infra/adapters`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：mock 测试不连接真实系统；先行记录目标实例和 Action 的只读/真实契约及验收方案，可与 02 内核并行；Adapter 实现消费 02 Task 2 的端口。真实协议若需副作用，仅在明确授权的隔离环境及实例范围单独验证并回读/撤销留证，不视为无写操作；Casdoor Service 统一引用，Octop P2-06 未验证禁止启用，不编造端点。
- [ ] 再运行 `go test ./internal/appops/infra/adapters`，预期 mock 契约测试通过；真实目标证据按下方独立门禁核验。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

Task 3 依赖 02 P1-J07、Task 1 的真实 Grant 接线和 Task 2 的真实目标契约共同通过 P1-J08；无联合准入则业务写开关保持关闭。

### Task 3: 授权闭环与撤销

**Files:**
- Create: `server/internal/appops/application/provision.go`
- Create: `server/internal/appops/api/provision.go`
- Create: `frontend/src/views/appops/GrantDetail.vue`
- Modify: `frontend/src/views/appops/api.ts`
- Test: `server/internal/appops/application/provision_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `ProvisionService.Request(ctx context.Context, actorID uint64, req PreviewRequest) (OperationPlan, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestProvisionReadBackAndRevoke：未验证不显示生效；授权后回读、撤销后再回读，超时保留 unknown`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：用计划固定的服务端操作执行单实例关系；仅撤销自身管理且无其他授权依据的关系；按实例准入与人工接管存量身份。
- [ ] 再运行 `go test ./internal/appops/application`，预期相关测试通过；普通受权账号完成预览、审批、执行、回读、撤销闭环；无权账号拒绝。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 4: 身份授权前端验收

**Files:**
- Create: `frontend/src/__tests__/appopsGrant.test.ts`
- Modify: `frontend/src/views/appops/GrantDetail.vue`
- Modify: `frontend/src/views/appops/route.ts`
- Modify: `frontend/src/i18n/zh-cn/appops.ts`
- Modify: `frontend/src/i18n/en/appops.ts`

**Interfaces:** 消费总计划 InstanceView 和 JobView；GrantDetail 使用服务端授权结果，不接受前端设置 actorID。

- [ ] 建立可编译骨架并写 `TestGrantStatusAndPermission`：verified 前不能显示生效；失权时不展示其他实例；菜单 routeName、权限及双语 key 均匹配。
- [ ] 在 `frontend` 运行 `pnpm test:run -- src/__tests__/appopsGrant.test.ts`，预期行为断言失败。
- [ ] 接入统一 API、服务端权限、状态展示和双语；普通账号在目标实例之外直接访问仍由目标端拒绝。
- [ ] 再运行该命令，预期测试通过；审阅变更并仅暂存本任务文件后小提交。

## 真实目标独立门禁

- [ ] 不在常规 `go test` 中执行目标写入。选点和只读检查可先行；若真实契约验证需要副作用，须先确认明确授权的隔离环境和实例范围、部署版本、服务身份作用域，单独验证授权关系写/回读/撤销及普通账号负向并留脱敏结果；该隔离验证不是业务写准入。缺任一项则业务写开关关闭。

## 切片出口

- [ ] 首期出口须含 02 Task 6 的基本备份/恢复验收；若选定场景需要组/角色映射或配置差异，先交付其最小必要能力并验收，完整模板编辑器仍后置。完成其他检查并记录版本与脱敏证据，未验证外部能力保持关闭。
- [ ] 核对该切片承担的 PRD 阶段任务，检查后向下一切片交付类型、权限及迁移记录。
