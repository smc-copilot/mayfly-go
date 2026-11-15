# Mayfly Enterprise Development Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 提供可审阅、按阶段执行的 Mayfly Enterprise 研发任务计划。

**Architecture:** 以只读目录和 Adapter 契约为起点，最小 Job 是所有远端写入前置；首写闭环后再扩展模板、持续收敛和治理。共用类型与方法在此文件冻结，分片只消费这里的建议契约。

**Tech Stack:** Go、Gin、GORM、IOC；Vue 3、TypeScript、Vite、Element Plus、Pinia、i18n。

**Spec:** [模块 PRD](../../../prd/Mayfly-go-应用运维模块PRD与研发任务拆分-V1.0.md)；[总体架构](../../Mayfly-go-二开基线分析与总体技术架构-V1.0.md)。

## Global Constraints

- 后端 `api → application → domain → infra`；错误必须处理，application/domain/infra 不使用 `biz.ErrIsNil`。
- 前端所有展示文本用 i18n，所有请求通过现有 `common/Api`；前端权限控件不能替代服务端授权。
- 实施时先读 `server/internal/pkg/config/app.go` 的 Version；未改版本时只追加该版本已有迁移批次的新 ID；历史定义、ID 和顺序不改，每条迁移自身幂等，删列前回填。修改 `pkg/` 或 `common/` 公共接口确需时先询问，不作为本计划当前阻塞。
- 所有业务远端写入须通过 P1-J08 和真实目标认证、作用域、写入/回读及撤销契约；为获取该契约证据所需的副作用验证，只能在已明确授权的隔离环境/实例范围单独执行，不能由业务写开关绕过门禁；实例/Action 写开关默认关闭。普通受权和无权账号均验收。未验证目标保持关闭。
- 首期固定服务端操作定义；不依赖完整模板编辑器。用户、组、配置、策略及运维写入均通过 Job；Plan 固定参数版本且执行前重验。
- 计划中的路径、接口、测试和命令均为未来任务；除标注现有参考外均为拟新增或拟修改，测试/构建未在本次运行。真实目标写验收必须确认已获授权的隔离环境与实例允许范围，不属于常规自动测试；所有 `go test` 默认仅运行 fake/本地隔离 fixture，真实契约测试默认跳过，需显式指定已获授权的目标并单独执行。

## Review Focus

- 凭据范围变化后旧能力错误地保持 ready：计划 01 Task 3 的 `TestCapabilityRevisionStale`。
- 已审批计划在排队期间撤权或被改参：计划 02 Task 3 的 `TestPlanApprovalRevalidation`。
- 远端已接受但响应丢失、租约过期或旧 worker 回写：计划 02 Task 4 的 `TestUnknownAndLeaseFencing`。
- 共用登录应用的未授权实例或跨组织公共资源被错误处理：计划 03 Task 1 的 `TestGrantScopeAndPublicUse`。
- 多组同优先级冲突或失败后误删外部关系：计划 04 Task 1/3 的 `TestRemainingGrantSources` 与 `TestConfigConflictDeterministic`。

---
## 证据与实施顺序

制定计划时的源：PRD 1,668 行、SHA256 `ECB69445F4C0BEF55E719C58AF793A2CA729FCD7B3CA343B3B6901D9974F4D4B`；架构 1,937 行、SHA256 `557FACA6AFA444042D1D63510C94807818299EE194F3EB15A680C3891E9F0CF6`。这两个哈希是文档快照，不是产品交付或部署验收。指定源码基线为 `feature/ver1.0` / `722ab5f58baf9c7014ed534927de6addd33713fe`；实施前记录实际 HEAD、工作区状态与工具版本，禁止覆盖用户改动。

依赖 DAG：P0 契约冻结 → 01 只读/能力；其后并行推进 02 Task 1–5a 的最小 Job 内核及 P1-J07、03 Task 1 的真实 Grant 和 Task 2 的目标选点/真实契约准备。02 Task 6 首期隔离恢复可在内核持久执行能力就绪后进行。P1-J07 + 03 真实目标契约证据 + 真实 Grant 接线共同形成 02 Task 5b 的 P1-J08；未通过前不得执行 03 Task 3 的业务写入。选点与只读核查可先行，契约若需副作用，只能另在获明确授权的隔离目标验证。首写闭环后推进 04 与 05 扩展；05 的只读观测可提前。01 的只读与 02 的契约工作在 P0 冻结后可并行。五份文档将 PRD 前两个只读切片合并为计划 01。

- [01 Registry / 只读能力](2026-11-14-mayfly-enterprise-01-registry-readonly.md)
- [02 最小 Job](2026-11-14-mayfly-enterprise-02-minimum-job.md)
- [03 首个受控写](2026-11-14-mayfly-enterprise-03-first-controlled-write.md)
- [04 用户组与模板](2026-11-14-mayfly-enterprise-04-groups-templates.md)
- [05 Reconcile 与治理](2026-11-14-mayfly-enterprise-05-reconcile-governance.md)

## 共享契约（建议，尚未实现）

下列名称仅在拟新增 `server/internal/appops/domain` 内使用，不将其视为既有公共接口。下文的 `ctx` 为 `context.Context`；ID/引用是服务端持久标识。字段可增加但不得改变以下语义。

```go
type InstanceRef struct { InstanceID uint64 }
type SubjectRef struct { Type string; ID string } // employee, group, service
type TargetRef struct { Type string; ID string; ResourceScope string } // application, instance, resource
type ActionCode string
type PlanID string
type PlanHash string
type ServerAuthRef struct { ActorID uint64; CredentialRef string; GrantRef string; GrantRevision uint64 }
type OperationResult struct {
    ExecutionStatus string // not_submitted, accepted, succeeded, failed, unknown
    VerificationStatus string // not_checked, pending, verified, mismatch, unknown
    RemoteObjectRef string; RemoteOperationID string; RemoteRevision string
    ErrorCode string; ErrorCategory string; EvidenceRef string; RedactedSummary string
    RetryAllowed bool; RetryAfter time.Duration
}
type AppDefinition struct { ID uint64; Code string; Name string; Status string }
type InstanceView struct { InstanceID uint64; Code string; HealthStatus string }
type Capability struct { Code ActionCode; SupportStatus string; VerificationStatus string; Enabled bool }
type PreviewRequest struct { Instance InstanceRef; Action ActionCode; ParameterObject []byte; IdempotencyKey string }
type ConfigLayer struct { Scope string; Priority int; Values map[string]any }
type ConfigPreview struct { Values map[string]any; Sources map[string]string; Conflicts []string }
type StateDiff struct { DesiredVersion string; DispatchedVersion string; ObservedVersion string; Status string }
type JobReport struct { JobID string; ExecutionStatus string; VerificationStatus string; StepEvidenceRefs []string }
type GovernanceView struct { Status string; EvidenceRef string }
type UsageView struct { Status string; TokenCount int64; PricingVersion string }
type OperationPlan struct {
    ID PlanID; Hash PlanHash; Instance InstanceRef; Action ActionCode
    AdapterVersion string; OperationVersion string; PolicyVersion string
    ParamRef string; ParamDigest string; GrantRef string; GrantRevision uint64
    PreconditionsRevision string; CredentialRef string; ExpiresAt time.Time
}
type Adapter interface {
    Execute(ctx context.Context, plan OperationPlan, auth ServerAuthRef) (OperationResult, error)
    Verify(ctx context.Context, plan OperationPlan, prior OperationResult, auth ServerAuthRef) (OperationResult, error)
}
```

通用授权契约：`GrantService.Authorize(ctx context.Context, subject SubjectRef, target TargetRef, action ActionCode) (bool, error)`；SubjectRef.Type 仅取 employee/group/service，TargetRef.Type 仅取 application/instance/resource，ID 是该类型内的稳定标识，ResourceScope 为目标资源范围，资源需提供实际范围。ActionCode 使用注册表中的明确动作，公共使用和内容管理是不同动作，不能从使用权推导管理权。实例便捷入口 `AuthorizeInstance(ctx context.Context, subject SubjectRef, ref InstanceRef, action ActionCode) (bool, error)` 在服务端将实例转换为 TargetRef 后调用通用契约。主体与目标从可信身份上下文和服务端资源记录解析，拒绝伪造类型、跨作用域及代理扩权；首写仍只涉及单实例一条授权关系。

前端共享类型在拟建 `frontend/src/views/appops/api.ts`：`interface InstanceView { instanceId: number; code: string; healthStatus: string }`；`interface JobView { jobId: string; executionStatus: string; verificationStatus: string }`；字段 JSON 使用 camelCase，由 API VO 显式转换。

执行和验证分离；accepted 不能当业务生效，unknown 先 Verify 或人工核对。Action 描述声明 schema、幂等作用域、风险、可重试条件、回读方式与补偿前置；所有输入、主体、凭据和 lease 均服务端重建。受限不可变参数对象的真实内容参与规范化摘要/hash，审计仅脱敏摘要；变更或撤权须重新预览审批。错误不能统一当可重试。`Execute` 返回 `error` 时若能证明未发送才用 not_submitted；一旦可能已发送、无法证明结果则用 unknown，先 Verify 或人工核对；目标明确拒绝且无副作用才用 failed。`ServerAuthRef` 仅是引用，执行前须重新验证申请人及代理、实例、Action、Grant 和凭据作用域，不能把引用本身当授权。

## 首写选点与开关

默认选一个实例、一条可回读且可安全撤销的授权关系；实施前记录应用与部署版本、隔离目标、授权主体/实例、目标 Action、服务身份作用域、幂等语义、真实写/回读/撤销协议及普通账号正负结果。未满足任一项则写开关保持关闭，可转选 P2-11 已验证场景。Octop 预开通属于跨仓库 P2-06；接口路径是 PRD 目标示意，须由 Octop 仓库确认并验收后才使用。

关闭实例/Action 开关时拒绝新建及未提交派发；已提交或 UNKNOWN 继续只读回读或转人工，不假定远端取消。重新启用须重验能力、版本、凭据、授权与 Plan；失效计划重新预览审批。后台队列仅唤醒，持久 Job/Attempt 与 lease 才是领取真源；AgentOps Run、业务 Run、Job 只用 ID 关联，Flow 审批回调只推进计划，不直接写远端。

## PRD 阶段任务归属

每个任务 ID 在下表仅登记一次；它指向主负责计划，后续扩展及外部前置仍按 PRD 依赖执行。首期出口含 01–03 与 02 Task 6 基本恢复；若所选首写场景需要 Group/Role 映射或配置差异，先交付该场景所需最小能力，完整 04/05 与编辑器仍后置。GOV-010 唯一主责任仍为 05 Task 10，其首期子验收见 02 Task 6；P5/P6 不要求首期全部交付。P2-06 为 Octop 仓库外部工作，目标端 Runtime/Gateway、WeKnora、NocoBase、S3 和 Langfuse 接口需按目标部署版本验证。

| PRD ID | 唯一主负责实施任务 |
| --- | --- |
| `P0-01` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-02` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-03` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-04` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-05` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-06` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-07` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-08` | [计划 01 Task 0](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-0-基线与契约冻结) |
| `P0-09` | [计划 02 Task 1](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-1-计划与持久对象) |
| `P0-10` | [计划 02 Task 1](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-1-计划与持久对象) |
| `P1-01` | [计划 01 Task 1](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-1-基线与迁移兼容) |
| `P1-02` | [计划 01 Task 2](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-2-只读目录与兼容-api) |
| `P1-03` | [计划 01 Task 4](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-4-目录与实例前端) |
| `P1-04` | [计划 01 Task 3](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-3-能力发现及健康) |
| `P1-05` | [计划 01 Task 3](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-3-能力发现及健康) |
| `P1-06` | [计划 01 Task 2](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-2-只读目录与兼容-api) |
| `P1-07` | [计划 01 Task 2](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-2-只读目录与兼容-api) |
| `P1-08` | [计划 01 Task 3](2026-11-14-mayfly-enterprise-01-registry-readonly.md#task-3-能力发现及健康) |
| `P1-J01` | [计划 02 Task 1](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-1-计划与持久对象) |
| `P1-J02` | [计划 02 Task 2](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-2-action-与最小-executor) |
| `P1-J03` | [计划 02 Task 4](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-4-租约unknown-与执行器) |
| `P1-J04` | [计划 02 Task 3](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-3-审批绑定及执行前授权) |
| `P1-J05` | [计划 02 Task 4](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-4-租约unknown-与执行器) |
| `P1-J06` | [计划 02 Task 5](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-5-任务界面和门禁) |
| `P1-J07` | [计划 02 Task 5](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-5-任务界面和门禁) |
| `P1-J08` | [计划 02 Task 5](2026-11-14-mayfly-enterprise-02-minimum-job.md#task-5-任务界面和门禁) |
| `P2-01` | [计划 03 Task 2](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-2-目标场景选点与契约) |
| `P2-02` | [计划 03 Task 2](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-2-目标场景选点与契约) |
| `P2-03` | [计划 03 Task 2](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-2-目标场景选点与契约) |
| `P2-04` | [计划 03 Task 1](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-1-身份和-grant-作用域) |
| `P2-05` | [计划 03 Task 1](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-1-身份和-grant-作用域) |
| `P2-06` | [计划 03 Task 2](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-2-目标场景选点与契约) |
| `P2-07` | [计划 03 Task 2](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-2-目标场景选点与契约) |
| `P2-08` | [计划 03 Task 3](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-3-授权闭环与撤销) |
| `P2-09` | [计划 03 Task 4](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-4-身份授权前端验收) |
| `P2-10` | [计划 03 Task 3](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-3-授权闭环与撤销) |
| `P2-11` | [计划 03 Task 3](2026-11-14-mayfly-enterprise-03-first-controlled-write.md#task-3-授权闭环与撤销) |
| `P3-01` | [计划 04 Task 1](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-1-组成员和剩余授权) |
| `P3-02` | [计划 04 Task 1](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-1-组成员和剩余授权) |
| `P3-03` | [计划 04 Task 2](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-2-发布版本与步骤) |
| `P3-04` | [计划 04 Task 2](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-2-发布版本与步骤) |
| `P3-05` | [计划 04 Task 3](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-3-配置确定性合并) |
| `P3-06` | [计划 04 Task 3](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-3-配置确定性合并) |
| `P3-07` | [计划 04 Task 2](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-2-发布版本与步骤) |
| `P3-08` | [计划 04 Task 4](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-4-模板与配置前端行为) |
| `P3-09` | [计划 04 Task 1](2026-11-14-mayfly-enterprise-04-groups-templates.md#task-1-组成员和剩余授权) |
| `P4-01` | [计划 05 Task 5](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-5-复杂-dag条件补偿与报告p4) |
| `P4-02` | [计划 05 Task 5](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-5-复杂-dag条件补偿与报告p4) |
| `P4-03` | [计划 05 Task 5](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-5-复杂-dag条件补偿与报告p4) |
| `P4-04` | [计划 05 Task 5](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-5-复杂-dag条件补偿与报告p4) |
| `P4-05` | [计划 05 Task 5](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-5-复杂-dag条件补偿与报告p4) |
| `P4-06` | [计划 05 Task 5](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-5-复杂-dag条件补偿与报告p4) |
| `P4-07` | [计划 05 Task 1](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-1-状态差异与漂移修复) |
| `P4-08` | [计划 05 Task 1](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-1-状态差异与漂移修复) |
| `P4-09` | [计划 05 Task 3](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-3-计量维护与可靠性) |
| `P4-10` | [计划 05 Task 3](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-3-计量维护与可靠性) |
| `P5-01` | [计划 05 Task 6](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-6-weknora-版本化-adapterp5按需) |
| `P5-02` | [计划 05 Task 7](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-7-nocobase-版本化-adapterp5按需) |
| `P5-03` | [计划 05 Task 8](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-8-s3-版本化-adapterp5按需) |
| `P5-04` | [计划 05 Task 4](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-4-p5-适配和外部执行器) |
| `P5-05` | [计划 05 Task 4](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-4-p5-适配和外部执行器) |
| `P5-06` | [计划 05 Task 9](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-9-adapter-兼容性和契约-cip5) |
| `P5-07` | [计划 05 Task 9](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-9-adapter-兼容性和契约-cip5) |
| `GOV-001` | [计划 05 Task 2](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-2-治理资产策略与可观测) |
| `GOV-002` | [计划 05 Task 2](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-2-治理资产策略与可观测) |
| `GOV-003` | [计划 05 Task 2](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-2-治理资产策略与可观测) |
| `GOV-004` | [计划 05 Task 2](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-2-治理资产策略与可观测) |
| `GOV-005` | [计划 05 Task 2](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-2-治理资产策略与可观测) |
| `GOV-006` | [计划 05 Task 3](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-3-计量维护与可靠性) |
| `GOV-007` | [计划 05 Task 3](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-3-计量维护与可靠性) |
| `GOV-008` | [计划 05 Task 2](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-2-治理资产策略与可观测) |
| `GOV-009` | [计划 05 Task 4](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-4-p5-适配和外部执行器) |
| `GOV-010` | [计划 05 Task 10](2026-11-14-mayfly-enterprise-05-reconcile-governance.md#task-10-恢复演练与治理前端) |

## 执行与检查方式

每个任务先新增行为测试并运行确认预期失败，再实现最小功能并运行通过；下列命令均在未来实施时运行。后端在 `server` 执行对应 `go test`，前端在 `frontend` 执行 `pnpm test:run -- ...`、`pnpm lint`、`pnpm type-check`、`pnpm build`。如 Go 或依赖不可用，记录阻塞，不将计划写成已通过。迁移任务用临时数据库重复执行、校验历史行和权限码；任何生产迁移不在本计划自动执行范围。

- [ ] 执行前核对 PRD/架构哈希、当前 Version、已有代码与工作区；如源发生变化先重新评审计划。
- [ ] 每项完成后检查 `git diff` 及阶段门禁，只暂存本任务相关文件，做小提交；不要覆盖已有改动。提交命令只在获准实施时运行。
