# Groups and Templates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在首写闭环后交付组同步及可版本化模板。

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

所有下列 Create 为拟新增；Modify 为拟修改的已存在文件，实际有无必要由测试决定。路径相对仓库根目录；迁移文件仅是当前版本示例，实施时重新读取 Version。完整模板编辑器与通用组/配置扩展依赖首写闭环；若首写所选场景需要组/角色映射或配置差异，先交付并验收该场景的最小必要能力，不依赖完整编辑器。P5/P6 和目标端契约按需单独排期。

### Task 1: 组成员和剩余授权

**Files:**
- Create: `server/internal/appops/domain/entity/group.go`
- Create: `server/internal/appops/application/group.go`
- Modify: `server/migration/migrations/v1_12/v1_12_3.go`
- Test: `server/internal/appops/application/group_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `GroupService.Reconcile(ctx context.Context, groupID uint64, instance InstanceRef) (OperationPlan, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestRemainingGrantSources：移除一组后仍有直接授权则不撤销；远端人工成员不删除`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：记录 managed_by/source_ref/remote_relation_ref，仅通过 Job 应用差异。
- [ ] 再运行 `go test ./internal/appops/application`，预期相关测试通过；一组多实例、部分失败和外部关系保护可验证。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 2: 发布版本与步骤

**Files:**
- Create: `server/internal/appops/domain/entity/template.go`
- Create: `server/internal/appops/application/template.go`
- Create: `frontend/src/views/appops/TemplateEditor.vue`
- Modify: `frontend/src/views/appops/api.ts`
- Test: `server/internal/appops/application/template_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `TemplateService.Publish(ctx context.Context, templateID uint64, version string) error`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestPublishedVersionImmutable：已发布版本不可覆盖，未知 Action 与依赖环拒绝`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：注册 Action、参数 Schema、前置 capability 与 DAG；发布固定版本并引用 Plan，不允许任意代码。
- [ ] 再运行 `go test ./internal/appops/application`，预期相关测试通过；旧 Job 引用原版本，模板编辑器在首写之后交付。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 3: 配置确定性合并

**Files:**
- Create: `server/internal/appops/domain/entity/config.go`
- Create: `server/internal/appops/application/config_merge.go`
- Create: `frontend/src/views/appops/ConfigDiff.vue`
- Modify: `frontend/src/views/appops/api.ts`
- Test: `server/internal/appops/application/config_merge_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `ConfigService.Merge(ctx context.Context, layers []ConfigLayer) (ConfigPreview, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestConfigConflictDeterministic：同优先级不同值无论输入顺序均拒绝；强制字段不可放宽；删除与未提供不同`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：固定作用域优先级、显式组优先级及 Schema 对对象/集合的规则；展示来源链，写入须目标支持及 Job。
- [ ] 再运行 `go test ./internal/appops/application`，预期 fake 配置合并测试通过，来源可解释；真实目标写/回读单独经授权隔离环境留证。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 4: 模板与配置前端行为

**Files:**
- Create: `frontend/src/__tests__/appopsTemplates.test.ts`
- Modify: `frontend/src/views/appops/TemplateEditor.vue`
- Modify: `frontend/src/views/appops/ConfigDiff.vue`
- Modify: `frontend/src/views/appops/route.ts`
- Modify: `frontend/src/i18n/zh-cn/appops.ts`
- Modify: `frontend/src/i18n/en/appops.ts`

**Interfaces:** TemplateEditor 接收 published: boolean；ConfigDiff 展示 ConfigPreview.sources 与 conflicts；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 创建可编译的最小骨架，再写 `TestPublishedReadOnlyAndConfigConflict：已发布版本不可编辑；冲突和来源显示；无权用户按钮及服务端请求均拒绝，中英文 key 存在`。
- [ ] 在相应工作目录运行 `pnpm test:run -- src/__tests__/appopsTemplates.test.ts`，预期编译成功、断言失败。
- [ ] 实现：为两页面接入统一 API 与权限码，拒绝在 UI 暴露 Secret；仅注册本切片菜单。
- [ ] 再运行 `pnpm test:run -- src/__tests__/appopsTemplates.test.ts`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

## 切片出口

- [ ] 完成上述任务与依赖，执行总计划所列后端/前端检查，记录命令、结果、版本和脱敏证据；未验证外部能力保持关闭。
- [ ] 核对该切片承担的 PRD 阶段任务，检查后向下一切片交付类型、权限及迁移记录。
