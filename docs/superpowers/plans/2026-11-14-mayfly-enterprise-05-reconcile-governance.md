# Reconcile and Governance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 分期交付状态治理、维护、观测与应用扩展。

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

所有下列 Create 为拟新增；Modify 为拟修改的已存在文件，实际有无必要由测试决定。路径相对仓库根目录；迁移文件仅是当前版本示例，实施时重新读取 Version。依赖上一份计划完成对应出口；P5/P6 和目标端契约按需单独排期。

执行顺序：Task 5（P4 DAG 扩展）先于 Task 1（状态模型、漂移）与 Task 3 的维护模板；Task 2 的只读观测可以在只读契约完成后提前；Task 6–9 为首期后按需扩展，Task 10 验收相关前端及在 02 Task 6 首期基本恢复基础上的深化演练；GOV-010 唯一主责任在 Task 10。

### Task 1: 状态差异与漂移修复

**Files:**
- Create: `server/internal/appops/application/reconcile.go`
- Create: `server/internal/appops/domain/entity/state.go`
- Create: `frontend/src/views/appops/StateDiff.vue`
- Modify: `frontend/src/views/appops/api.ts`
- Test: `server/internal/appops/application/reconcile_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `Reconciler.Diff(ctx context.Context, target InstanceRef) (StateDiff, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestStaleNotDrift：读取失败或过期标 unknown/stale；只比较管理字段，反复失败暂停告警`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：分别保存 desired/dispatched/observed，修复生成新计划审批，限流并隔离实例。
- [ ] 再运行 `go test ./internal/appops/application`，预期相关测试通过；漂移证据、修复审批及回读闭环。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 2: 治理资产、策略与可观测

**Files:**
- Create: `server/internal/appops/application/governance.go`
- Create: `server/internal/appops/api/governance.go`
- Create: `frontend/src/views/appops/Governance.vue`
- Modify: `server/internal/octop/api/trace.go`
- Test: `server/internal/appops/application/governance_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `GovernanceService.ReadEvidence(ctx context.Context, ref InstanceRef) (GovernanceView, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestMissingTraceNotZero：无权限、采样缺失与延迟显 unknown；正文无独立权限拒绝；TestAssetPolicyReadback：发布固定依赖、策略目标回读版本不符显示未生效，公共使用与管理权限分离`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application ./internal/octop/api`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：保留资产源标识/版本/依赖，关联用户、专家、会话、Trace；策略目标版本分离且发布走 Job 和目标回读。
- [ ] 再运行 `go test ./internal/appops/application ./internal/octop/api`，预期相关测试通过；只读观测可提前；真实端不支持时不声明策略生效。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 3: 计量、维护与可靠性

**Files:**
- Create: `server/internal/appops/application/usage.go`
- Create: `server/internal/appops/application/maintenance.go`
- Create: `frontend/src/views/appops/Maintenance.vue`
- Modify: `frontend/src/views/appops/api.ts`
- Test: `server/internal/appops/application/usage_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `UsageService.Summarize(ctx context.Context, ref InstanceRef) (UsageView, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestUsageDedupAndQuotaEvidence：共享调用去重；无 Gateway 生效证据不显示硬配额；报价版本与账单区分；TestMaintenanceApproval：恢复高风险需审批、无目标契约不可执行`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：记录来源、时间窗、定价版本及差异；维护能力按版本和权限启用，备份/密钥恢复演练并保留证据。
- [ ] 再运行 `go test ./internal/appops/application`，预期相关测试通过；限额及维护写入须 P1-J08 和目标执行/回读契约。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 4: P5 适配和外部执行器

**Files:**
- Create: `server/internal/appops/infra/adapters/rest.go`
- Create: `server/internal/appops/application/external_executor.go`
- Modify: `server/internal/agentops/application/proposal_exec.go`
- Test: `server/internal/appops/infra/adapters/rest_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `ExternalExecutor.Submit(ctx context.Context, actorID uint64, planID PlanID) (string, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestExternalExecutorScope：未授权目标或任意地址拒绝；Agent 声明不构成授权，Run 不变成 Job`。
- [ ] 在 `server` 运行 `go test ./internal/appops/infra/adapters`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：P5 按版本核实 WeKnora/NocoBase/S3，REST/脚本仅注册目标与 Action；所有写入进入固定 Job。
- [ ] 再运行 `go test ./internal/appops/infra/adapters`，预期相关测试通过；跨系统协议通过前保持 disabled；外部写受目标端回读门禁。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 5: 复杂 DAG、条件补偿与报告（P4）

**Files:**
- Create: `server/internal/appops/application/dag_executor.go`
- Create: `server/internal/appops/application/report.go`
- Test: `server/internal/appops/application/dag_executor_test.go`

**Interfaces:** DAGExecutor.Run(ctx context.Context, jobID string) error；ReportService.Get(ctx context.Context, jobID string) (JobReport, error)；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestDagCycleAndSafeCompensation：依赖环拒绝；不同对象冲突锁隔离；不可逆或外部关系不自动补偿，审批过期不可继续`。
- [ ] 在相应工作目录运行 `go test ./internal/appops/application`，预期编译成功、断言失败。
- [ ] 实现：扩展 P1B 的 DAG、冲突域、条件补偿、失效审批和聚合报告；仅 Action 声明允许并满足前置条件才补偿。
- [ ] 再运行 `go test ./internal/appops/application`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

### Task 6: weknora 版本化 Adapter（P5，按需）

**Files:**
- Create: `server/internal/appops/infra/adapters/weknora.go`
- Test: `server/internal/appops/infra/adapters/weknora_test.go`

**Interfaces:** WeknoraAdapter 实现共享 Adapter Execute/Verify；注册只读能力及版本范围；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestWeknoraContract：不支持或未验证返回 unknown/unsupported；权限不足拒绝；假目标写后回读一致`。
- [ ] 在相应工作目录运行 `go test ./internal/appops/infra/adapters -run TestWeknoraContract`，预期编译成功、断言失败。
- [ ] 实现：先确认目标部署版本、认证、scope、端点和能力，再用 fake 验证协议；真实写/撤销仅隔离目标且取得授权后单独验收，开关默认关闭。
- [ ] 再运行 `go test ./internal/appops/infra/adapters -run TestWeknoraContract`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

### Task 7: nocobase 版本化 Adapter（P5，按需）

**Files:**
- Create: `server/internal/appops/infra/adapters/nocobase.go`
- Test: `server/internal/appops/infra/adapters/nocobase_test.go`

**Interfaces:** NocobaseAdapter 实现共享 Adapter Execute/Verify；注册只读能力及版本范围；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestNocobaseContract：不支持或未验证返回 unknown/unsupported；权限不足拒绝；假目标写后回读一致`。
- [ ] 在相应工作目录运行 `go test ./internal/appops/infra/adapters -run TestNocobaseContract`，预期编译成功、断言失败。
- [ ] 实现：先确认目标部署版本、认证、scope、端点和能力，再用 fake 验证协议；真实写/撤销仅隔离目标且取得授权后单独验收，开关默认关闭。
- [ ] 再运行 `go test ./internal/appops/infra/adapters -run TestNocobaseContract`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

### Task 8: s3 版本化 Adapter（P5，按需）

**Files:**
- Create: `server/internal/appops/infra/adapters/s3.go`
- Test: `server/internal/appops/infra/adapters/s3_test.go`

**Interfaces:** S3Adapter 实现共享 Adapter Execute/Verify；注册只读能力及版本范围；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestS3Contract：不支持或未验证返回 unknown/unsupported；权限不足拒绝；假目标写后回读一致`。
- [ ] 在相应工作目录运行 `go test ./internal/appops/infra/adapters -run TestS3Contract`，预期编译成功、断言失败。
- [ ] 实现：先确认目标部署版本、认证、scope、端点和能力，再用 fake 验证协议；真实写/撤销仅隔离目标且取得授权后单独验收，开关默认关闭。
- [ ] 再运行 `go test ./internal/appops/infra/adapters -run TestS3Contract`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

### Task 9: Adapter 兼容性和契约 CI（P5）

**Files:**
- Create: `server/internal/appops/infra/adapters/compatibility.go`
- Create: `server/internal/appops/infra/adapters/contract_test.go`
- Create: `frontend/src/views/appops/AdapterRegistry.vue`

**Interfaces:** Compatibility.Check(appVersion string, adapterVersion string) (bool, error)；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestContractMatrix：不兼容版本拒绝、缺凭据作用域不可写；所有 fake Adapter 通过同一契约`。
- [ ] 在相应工作目录运行 `go test ./internal/appops/infra/adapters`，预期编译成功、断言失败。
- [ ] 实现：受控 REST/脚本限制目标白名单及注册 Action；将契约测试加入现有 CI 前先核对实际工作流文件；默认测试不写现场。
- [ ] 再运行 `go test ./internal/appops/infra/adapters`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

### Task 10: 恢复演练与治理前端

**Files:**
- Create: `frontend/src/__tests__/appopsGovernance.test.ts`
- Modify: `frontend/src/views/appops/StateDiff.vue`
- Modify: `frontend/src/views/appops/Governance.vue`
- Modify: `frontend/src/views/appops/Maintenance.vue`
- Modify: `frontend/src/views/appops/AdapterRegistry.vue`
- Modify: `frontend/src/views/appops/route.ts`
- Modify: `frontend/src/i18n/zh-cn/appops.ts`
- Modify: `frontend/src/i18n/en/appops.ts`

**Interfaces:** GovernanceView.status、UsageView.status 用 unknown 表示缺失；StateDiff.status 用 stale 或 unknown；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestStaleAndPrivateTrace：stale 非漂移，失权后正文清除；TestUsageUnknown：缺失不显示零；TestAdapterRegistryVersion：不兼容版本与禁用状态可见、无权操作被拒；路由权限和双语 key 存在`。
- [ ] 在相应工作目录运行 `pnpm test:run -- src/__tests__/appopsGovernance.test.ts`，预期编译成功、断言失败。
- [ ] 实现：按接口返回状态显示，正文独立授权；部署环境另演练数据库与密钥恢复、租约过期及凭据不可用并保存脱敏证据。
- [ ] 再运行 `pnpm test:run -- src/__tests__/appopsGovernance.test.ts`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

## 切片出口

- [ ] 完成上述任务与依赖，执行总计划所列后端/前端检查，记录命令、结果、版本和脱敏证据；未验证外部能力保持关闭。
- [ ] 核对该切片承担的 PRD 阶段任务，检查后向下一切片交付类型、权限及迁移记录。
