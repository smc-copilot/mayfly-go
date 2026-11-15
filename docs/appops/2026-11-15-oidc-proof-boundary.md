# OIDC 身份证明原型的接入边界

本地原型固定使用服务端配置的 RSA 公钥集和 RS256，签名校验绑定精确 issuer、audience、受信附加 audience、azp、iat、exp、nonce 和 kid。完整配置摘要覆盖版本、issuer、audience、附加 audience、最大令牌年龄与全部 key 指纹。挑战只保存随机 nonce 的摘要，并绑定当前 Mayfly 账号、配置版本和摘要；同一 SQLite 事务重验账号、权限、可信配置及密钥，消费挑战并写入最小证明。证明不含 token 或私钥。

原型目前没有 HTTP 路由、IOC 接线或真实外部目录来源，不产生用户自动绑定，也不证明 Casdoor 目录同步完整。接入前仍需完成：

- 在真实授权码流程中由服务端创建一次性挑战并绑定会话与 state，验证回调、nonce、issuer、audience 及所有相关授权码流程要求；不得接受浏览器自报 issuer、配置版本或已验证结论。
- 证明受信配置安装、轮换、撤销及版本不可复用的唯一写路径，覆盖所有进程与数据库锁协议；在证明被使用时重新核对有效期、配置状态、账号和管理权限。
- 证明 issuer/sub 与目标目录用户的稳定关联、完整同步与来源 revision；现有 Casdoor 快照的 SourceId 可能回退至用户名，不能作为该证明。
- 用目标数据库和真实部署的时间、时区、锁等待及并发回归验证。当前权威实现仅允许 SQLite；本机缺可用 C 编译器，Go race 检测尚未运行。

OAuth 登录现有的 UserIdentifier 是可配置字段，并非已验证的 OIDC issuer/sub；Mayfly 会话 JWT 不能代替外部 ID token 证明。
