# AppOps 隔离 SQLite 备份恢复演练记录

日期：2026-11-15（本地环境）。本记录不含密钥、参数值、真实用户或目标环境数据。

演练使用测试进程专用临时目录、独立 SQLite 文件、随机测试密钥和随机参数。通过 SQLite `VACUUM INTO` 实际生成备份，再修改源库并将备份复制到另一文件恢复；对恢复库执行 `PRAGMA integrity_check`。临时目录在测试结束时由测试框架清理，密钥仅保存在进程内存，数据库与备份字节均检查不包含密钥、其 Base64 表示或测试参数。

验证项：恢复后计划哈希、Job 与 Step/Attempt 关联及状态、幂等重放；使用真实参数仓储、真实 Job 读取授权服务及隔离权限夹具验证授权与越权拒绝；恢复前密文在新旧版本密钥共存时可读取，缺旧版本密钥、同版本错误密钥和 AAD 不匹配时均拒绝；损坏备份的完整性检查拒绝通过。该演练没有请求外部系统。

执行命令（工作目录为 `server`，测试时 `GOPROXY=off`）：

```text
go test -mod=readonly ./internal/appops/infra/persistence -run TestSQLiteIsolatedBackupRestoreAndKeyLoss -count=1 -v
```

实际使用临时 Go 1.27.4 工具链，2026-11-15 运行结果：`PASS`，目标包退出码 0。实现和断言见 `server/internal/appops/infra/persistence/backup_recovery_test.go`。权限和实例来源使用测试夹具；演练不证明 MySQL 并发或恢复能力、部署系统的密钥托管、真实备份/恢复流程、恢复时间或生产 RPO，也不构成业务远端写准入证据。
