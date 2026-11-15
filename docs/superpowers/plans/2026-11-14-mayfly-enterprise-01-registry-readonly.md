# Registry and Readonly Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 交付应用目录、兼容实例和只读能力。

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

### Task 0: 基线与契约冻结

**Files:**
- Create: `docs/appops/baseline-contracts.md`

**Interfaces:** 产出版本记录、对象/字段责任矩阵、权限/公共范围、Adapter/Plan 契约及迁移策略的评审记录；其他类型消费[总计划共享契约](2026-11-14-mayfly-enterprise-development-plan.md#共享契约建议尚未实现)。

- [ ] 建立冻结记录并执行 `TestBaselineContractDocument：人工核对工作区 HEAD、Version、旧 Casdoor 映射及来源字段完整，并记录结果`。
- [ ] 在相应工作目录运行 `git diff --check`，预期无空白错误；该文档核对任务不需要自动化失败测试。
- [ ] 实现：文档记录 PRD P0-01～08 指定事实与变化；读 `server/internal/pkg/config/app.go` 并查历史迁移，不改产品代码或数据库。
- [ ] 再运行 `git diff --check`，预期测试通过；真实目标接口另走授权隔离环境门禁。
- [ ] 检查 diff、权限和脱敏，仅暂存本任务文件并小提交（未来执行）。

### Task 1: 基线与迁移兼容

**Files:**
- Create: `server/internal/appops/domain/entity/registry.go`
- Create: `server/internal/appops/infra/persistence/registry.go`
- Modify: `server/migration/migrations/v1_12/v1_12_3.go`
- Test: `server/internal/appops/infra/persistence/registry_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `RegistryRepository.Save(ctx context.Context, def AppDefinition) (uint64, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestRegistryUniqueAndMigrationTwice：重复 code 拒绝，迁移执行两次不重复权限及数据；旧 Octop ID、关联仍在`。
- [ ] 在 `server` 运行 `go test ./internal/appops/infra/persistence ./migration/migrations/...`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：建立产品/实例唯一键，迁移追加依据实施时 Version；定义 appops 实体与仓储，IOC 在 Task 2 接线。
- [ ] 再运行 `go test ./internal/appops/infra/persistence ./migration/migrations/...`，预期相关测试通过；新实体可保存，历史数据完整。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 2: 只读目录与兼容 API

**Files:**
- Create: `server/internal/appops/application/registry.go`
- Create: `server/internal/appops/api/registry.go`
- Create: `server/internal/appops/init/init.go`
- Modify: `server/main.go`
- Modify: `server/internal/octop/init/init.go`
- Test: `server/internal/appops/api/registry_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `RegistryService.GetInstance(ctx context.Context, actorID uint64, ref InstanceRef) (InstanceView, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestInstanceScopeAndLegacyMapping：受权实例可读，伪造 instance ID 被拒，旧实例映射保留 ID`。
- [ ] 在 `server` 运行 `go test ./internal/appops/api ./internal/octop/...`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：按实例校验服务端权限，沿用 Octop 只读读取与 Casdoor Service；禁止新增第三套 Casdoor 连接。
- [ ] 再运行 `go test ./internal/appops/api ./internal/octop/...`，预期相关测试通过；实例只读回归保留用户、专家、会话与 Trace。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 3: 能力发现及健康

**Files:**
- Create: `server/internal/appops/domain/adapter/capability.go`
- Create: `server/internal/appops/application/capability.go`
- Modify: `server/internal/casdoor/application/services.go`
- Test: `server/internal/appops/application/capability_test.go`

**Interfaces:** 消费总计划共享契约；产出建议签名 `CapabilityService.Discover(ctx context.Context, ref InstanceRef) ([]Capability, error)`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestCapabilityRevisionStale：凭据 revision 改变置 stale；unsupported 或只读凭据不能写；失败健康为 unknown`。
- [ ] 在 `server` 运行 `go test ./internal/appops/application`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：按类型 support、实例 verification、enabled 分离存储；只读发现和健康验证使用已核实协议。
- [ ] 再运行 `go test ./internal/appops/application`，预期模拟只读能力测试通过；真实实例另按切片出口核验，写开关关闭。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

### Task 4: 目录与实例前端

**Files:**
- Create: `frontend/src/views/appops/route.ts`
- Create: `frontend/src/views/appops/api.ts`
- Create: `frontend/src/views/appops/InstanceList.vue`
- Create: `frontend/src/i18n/zh-cn/appops.ts`
- Create: `frontend/src/i18n/en/appops.ts`
- Modify: `frontend/src/router/dynamicRouter.ts`
- Test: `frontend/src/__tests__/appopsInstance.test.ts`

**Interfaces:** 消费总计划共享契约；产出建议签名 `getInstance(id: number): Promise<InstanceView>；InstanceView.instanceId: number`。actorID 从服务端登录或受托主体上下文提取，不信任请求字段；调用方不得替代服务端授权。

- [ ] 建立可编译的最小类型和接口骨架，再编写行为测试 `TestInstanceSwitchIgnoresStaleResponse：实例 A 慢响应晚于 B 时页面仍显示 B，未授权不展示数据；TestRoutePermissionAndTranslations：routeName 与菜单权限对应且中英文 key 均存在`。
- [ ] 在 `frontend` 运行 `pnpm test:run -- src/__tests__/appopsInstance.test.ts`，预期编译成功且行为断言失败；若依赖/工具缺失则记录阻塞。
- [ ] 实现：使用 route.ts 自动发现和 common/Api，菜单 routeName 与权限码匹配，新增双语；已有 dynamicRouter 不需改变则不修改。
- [ ] 再运行 `pnpm test:run -- src/__tests__/appopsInstance.test.ts`，预期相关测试通过；页面切换、权限和 i18n 验收通过。
- [ ] 审阅本任务 diff 和权限、脱敏、i18n；暂存该任务文件并小提交（未来实施时执行，不自动提交其他改动）。

## 切片出口

- [ ] 完成上述任务与依赖，执行总计划所列后端/前端检查，记录命令、结果、版本和脱敏证据；未验证外部能力保持关闭。
- [ ] 核对该切片承担的 PRD 阶段任务，检查后向下一切片交付类型、权限及迁移记录。
