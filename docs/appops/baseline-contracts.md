# AppOps 首期基线与契约记录

- 本轮起点：`feature/ver1.0`，HEAD `722ab5f58baf9c7014ed534927de6addd33713fe`；工作区原有 Octop 代码修改和未跟踪文档须保留。
- 实施时 `server/internal/pkg/config/app.go` 的 `Version` 为 `v1.12.3`，新增迁移收口在 `v1_12_3.go`，使用 `v1.12.3-` 新 ID；历史迁移不改，重复执行须幂等。
- Mayfly 产品类型、Casdoor OAuth 应用与 Octop 部署实例分别识别。既有 Octop 实例及旧 Casdoor 快照 ID 和关联保留；统一 Casdoor 管理使用 `internal/casdoor` 服务模型。
- 员工主数据以 HR/明确唯一维护系统为准，认证主体及凭据以 Casdoor/身份源为准；Mayfly 管理授权意图，目标应用是账号与授权实际状态的真源。不得按邮箱或姓名自动合并。
- 组织归属、应用准入和公共资源共享分开；公共使用与内容管理分别授权，实例权限由目标端或 Gateway 强制。AppOps 本地管理读需要独立权限码和实例资源权限。
- Adapter 按类型支持、实例验证、启用开关分开；没有真实实例证据的能力保持未知/未验证。写入在 P1B 联合门禁前关闭，审批绑定固定计划，结果未知须先回读。

本记录是实施基线，不表示目标端 API、写能力或生产环境已经验证。共享 Action、Plan 和 Grant 契约以研发总计划为准。
