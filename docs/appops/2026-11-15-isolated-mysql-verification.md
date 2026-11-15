# AppOps 隔离 MySQL 验证记录（2026-11-15）

- MySQL Community Server 8.4.13 Windows ZIP，来自 Oracle 官方下载站；下载归档 MD5 与官方发布摘要一致（7b94489d5524dea9b27097068bea25a8）。
- 专用临时数据目录、随机测试凭据、回环地址与临时端口；无系统服务或生产连接。测试后服务停止，凭据文件移除。
- `go test -mod=readonly -tags appops_mysql_fixture ./internal/appops/infra/persistence ./migration/migrations/v1_12 -run '^TestIsolatedMySQL' -count=1 -v`：通过。
- 实测同键并发提交得到同一个 Job；Job 行锁取消后 claim 不成功；等待锁期间租约到期后 claim 不成功。
- 当前版本 Job、身份及操作者身份迁移在新库各执行两次成功；移除 Job 唯一索引后重执行被拒绝。
- 范围不包括 Graph、审批回调、全部迁移组合、生产账号/网络/数据、真实目标或生产部署；不代表 MySQL 全量兼容或生产验收。
- 测试须显式启用 build tag，提供仅指向专用临时实例的客户端配置与期望数据目录；运行前应新建空测试库，运行后停止本任务实例并安全处理临时凭据。

补充验证：Grant 作用域持锁时同范围新增及撤销等待，回滚不增加 revision；单步 Submit、添加 Step/Attempt、领取、UNKNOWN、恢复领取、核对成功和取消均推进 FailureChangeScope 修订。计划 GrantScopeKey/GrantScopeRevision 字段迁移重复执行通过。测试通过日期同上；ready 使用测试夹具直接设置，不代表审批路径验证。MySQL 的 CURRENT_TIMESTAMP 整秒精度造成租约过期边界可能延迟至下一秒；会话 SYSTEM 与 Go Local 仅在当前本机环境检验，跨时区未覆盖。图状态机、完整写入口和生产执行未验。

后续图审批验证发现待修缺陷：隔离 MySQL 的 DATETIME 往返将新计划过期时间从微秒精度截断至毫秒，导致重新计算的 PlanHash 不一致；因此当时图计划在保存阶段被拒绝，审批合法/篡改/缺节点分支均尚未完成实库验证。不得将前述单步结果解释为图审批通过；待修复后需以新临时实例复验。

修复复验：新计划到期时间在哈希和保存前统一转 UTC 并截至整秒后，重新初始化隔离 MySQL 8.4.13；图审批合法流程通过，删图节点、伪节点哈希及缺运行节点均拒绝；scope 更新持锁时审批等待，更新提交后拒绝旧 scope。该验证不启用 GraphWorker，也不验证真实目标、完整生产部署或历史已保存计划。

Graph 状态机隔离试验（仅 build-tag 测试开关）：claim、renew、过期 UNKNOWN、恢复领取、只读核对、依赖后续领取和取消通过；两 Job 依赖隔离、scope 锁等待以及 session 时区不一致拒绝通过。初次双 Job 测试暴露 MySQL no-op UPDATE changed-rows=0 被误判冲突，修复后在新建测试库复验通过。Graph MySQL 生产入口仍关闭；这些测试不证明目标执行或所有跨进程并发。
