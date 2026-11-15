# Minimum Job Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 交付写入前置的持久最小任务内核。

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

所有下列 Create 为拟新增；Modify 为拟修改的已存在文件，实际有无必要由测试决定。路径相对仓库根目录；迁移文件仅是当前版本示例，实施时重新读取 Version。依赖 01 的 P0 冻结与 P1-04；任务顺序为 Task 1 → Task 2 → Task 3 和 Task 4 → Task 5a（P1-J07）→ Task 5b（P1-J08 联合准入），Task 6 在 Task 4 的持久执行/恢复可用后可并行。03 Task 1/2 的 Grant 与选点契约可先行或并行，Task 5 的 P1-J08 是联合准入，不是内核完成的前提。P5/P6 按需后置。

### Task 1: 计划与持久对象

**Files:**
- Create: `server/internal/appops/domain/entity/plan.go`
- Create: `server/internal/appops/domain/entity/job.go`
- Create: `server/internal/appops/infra/persistence/job.go`
- Create: `server/internal/appops/domain/repository/job.go`
- Create: `server/internal/appops/infra/persistence/plan_parameters.go`
- Modify: `server/migration/migrations/v1_12/v1_12_3.go`
- Test: `server/internal/appops/infra/persistence/job_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `PlanRepository.Save(ctx context.Context, plan OperationPlan) error；JobRepository.Submit(ctx context.Context, planID PlanID, key string) (string, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestIdempotencySameAndDifferent：同目标动作同键同参复用，同键异参拒绝，提交事务崩溃可恢复`。
- [ ] 在 `server` 运行 `go test ./internal/appops/infra/persistence`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：先冻结 P0-09/10 的计划、结果、租约恢复和数据分级契约；分别建 Plan、受限固定参数、Job/Step/Attempt 表及仓储；唯一索引限定目标/动作/幂等键，摘要覆盖真实参数，计划和任务同事务提交；不暴露参数明文。
- [ ] 再运行 `go test ./internal/appops/infra/persistence`，预期相关测试通过；重复提交和迁移幂等可核验。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 2: Action 与最小 Executor

**Files:**
- Create: `server/internal/appops/domain/adapter/action.go`
- Create: `server/internal/appops/application/executor.go`
- Test: `server/internal/appops/application/action_executor_test.go`

**Interfaces:** 依赖 01 的 P1-04 和 Task 1；实现总计划 `Adapter.Execute/Verify` 和 `Executor.Run(ctx context.Context, jobID string, leaseToken string) (OperationResult, error)`。使用版本固定的服务端操作定义；不依赖完整模板编辑器。

- [ ] 建立可编译骨架并写 `TestActionAndOperationResult`：注册 Action 且 capability 匹配时 fake Adapter 返回 accepted/pending；unsupported 拒绝；未知结果不标成功。
- [ ] 在 `server` 运行 `go test ./internal/appops/application -run TestActionAndOperationResult`，预期行为断言失败。
- [ ] 实现 Action 的 Schema、风险、幂等域和回读声明，以及消费 `OperationResult` 的最小 Executor；此阶段仅用 fake，不执行远端业务写。
- [ ] 重跑上述命令，预期通过；检查 diff 后仅暂存相关文件并小提交（未来执行）。

Task 2 对应 P1-J02，必须先于 Task 3 的 P1-J04。Task 3/4 的内核测试可注入 fake Grant 校验，P1-J07 不要求 03 的真实 Grant 实现先完成；通过 P1-J08 前必须接入并复测 03 Task 1 的真实 Grant。

### Task 3: 审批绑定及执行前授权

**Files:**
- Create: `server/internal/appops/application/plan.go`
- Create: `server/internal/appops/application/approval.go`
- Create: `server/internal/appops/init/flow_bridge.go`
- Modify: `server/internal/flow/application/procinst_biz.go`
- Modify: `server/internal/appops/init/init.go`
- Test: `server/internal/appops/application/plan_test.go`

**Interfaces:** 依赖 Task 2 的 Action/OperationResult/最小 Executor；消费总计划共享契约；产出建议签名 `PlanService.Preview(ctx context.Context, actorID uint64, req PreviewRequest) (OperationPlan, error)；PlanService.Approve(ctx context.Context, planID PlanID, hash PlanHash, approverID uint64) error`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestPlanApprovalRevalidation：审批后改参或策略版本、到期、排队撤权均拒绝执行；重复 Flow 回调不重复建 Job`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application ./internal/flow/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：在 appops init 注册 Flow 业务 handler 并装配权限路由，实际需要时修改现有 Flow 文件；Flow 回调仅绑定 ID/hash 并幂等推进；派发前重验主体、Grant revision、目标、凭据和固定版本，不读取可变表单。
- [ ] 再运行 `go test ./internal/appops/application ./internal/flow/application`，预期相关测试通过；失效计划须重新预览审批。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 4: 租约、UNKNOWN 与执行器

**Files:**
- Modify: `server/internal/appops/application/executor.go`
- Create: `server/internal/appops/infra/persistence/lease.go`
- Modify: `server/internal/agentops/application/proposal_gateway.go`
- Test: `server/internal/appops/application/executor_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `Executor.Run(ctx context.Context, jobID string, leaseToken string) (OperationResult, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestUnknownAndLeaseFencing：提交响应丢失只回读；过期 worker 写回被拒；重启接管不重发未知写`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application ./internal/agentops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：使用共享 Adapter Execute/Verify，事务领取与心跳；AgentOps 提案桥接仅创建 Job，Run 保持独立；取消停止派发并继续核对。
- [ ] 再运行 `go test ./internal/appops/application ./internal/agentops/application`，预期相关测试通过；故障注入、重试限制和关闭开关后的 UNKNOWN 核对通过。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 5: 任务界面和门禁

Task 5a（内核）：先完成 UI 与 P1-J06，并汇总 Task 3/4 的测试形成 P1-J07，不等待 03。Task 5b（联合准入）：P1-J07、03 Task 1 真实 Grant 接线和 03 Task 2 真实契约证据均完成后才评定 P1-J08；Task 5a 可先完成、交付并提交。

**Files:**
- Create: `server/internal/appops/api/job.go`
- Create: `frontend/src/views/appops/JobDetail.vue`
- Modify: `frontend/src/views/appops/api.ts`
- Test: `frontend/src/__tests__/appopsJobDetail.test.ts`

**Interfaces:** 消费总计划共享契约；产出建议签名 `getJob(id: string): Promise<JobView>；JobView.executionStatus 和 verificationStatus 均为 string，类型声明位于 frontend/src/views/appops/api.ts`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestJobStatesAndClosedSwitch：执行 succeeded、验证 pending 分别显示；关闭后已提交 unknown 继续核对；P1-J07 汇总幂等、失效计划、撤权和故障测试证据；P1-J08 还须 03 Task 1 的真实 Grant 接线与 03 Task 2 的目标真实契约`。
- [ ] 在 `frontend` 运行 `pnpm test:run -- src/__tests__/appopsJobDetail.test.ts`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：服务端脱敏返回计划和证据，前端展示审批/执行/验证状态；P1-J07 是内核出口；与 03 Task 1 的真实 Grant 接线和 Task 2 真实目标契约证据联合检查后才通过 P1-J08，才允许业务写。
- [ ] 再运行 `pnpm test:run -- src/__tests__/appopsJobDetail.test.ts`，预期相关测试通过；普通账号与无权账号的任务查看及动作权限分别验证。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 6: 首期基本备份与恢复验收

**Files:**
- Create: `server/internal/appops/infra/persistence/recovery_test.go`
- Create: `docs/appops/first-phase-recovery-runbook.md`

**Inputs:** Task 1、2、4 的持久 Job/Attempt、租约及 UNKNOWN 恢复能力；隔离测试数据库、脱敏 Job/执行证据样本、测试密文与独立测试密钥、最小授权账号和无权账号。仅使用本地隔离 fixture，不接生产或真实目标。

- [ ] 编写 `TestIsolatedJobEvidenceAndCredentialRecovery`：备份并恢复 Job/Attempt、证据、测试密文与密钥，核对 ID、状态及证据引用一致；恢复后扫描过期租约/UNKNOWN 只核对不盲重发；缺密钥时拒绝解密且记录受控错误。
- [ ] 在 `server` 运行 `go test ./internal/appops/infra/persistence -run TestIsolatedJobEvidenceAndCredentialRecovery`，预期编译成功且断言失败；实现隔离 fixture 和恢复流程后再运行，预期通过。
- [ ] 以无权账号验证不能读取恢复凭据或敏感证据，审计仅含脱敏摘要；记录 fixture 版本、备份/恢复步骤、结果和脱敏证据到恢复手册，不记录密钥明文。
- [ ] 复核仅隔离目标、无生产操作，检查 diff 并仅暂存相关文件小提交（未来实施）。这是 GOV-010 的首期子验收，其唯一主责任及更广演练仍在计划 05 Task 10。

## 切片出口

- [ ] 内核出口：Task 1–5 完成并取得 P1-J07 证据；P1-J08 须再联合 03 Task 1/2 的真实 Grant 接线及目标契约证据，未通过不执行业务写。Task 6 首期基本恢复单独验收；未验证外部能力保持关闭。
- [ ] 核对该切片承担的 PRD 阶段任务，检查后向下一切片交付类型、权限及迁移记录。
