# Casdoor 身份来源边界（本地源码核查）

核查对象是本地 `E:/git/casdoor` 的提交 `d61ee823196151e9c282d497a78ec66a800ea91f`，不是现场版本或现场配置证据。未连接远端。当前 AppOps 身份登记的可信来源和事务见证仍须保持未配置，不能把现有目录同步状态当作完整身份来源。

- 该检出版本的令牌签发逻辑以 `originBackend` 为 issuer、`user.Id` 为 subject（`object/token_jwt.go:647,663-665`）；issuer 来自请求主机及服务端配置（`object/wellknown_oidc_discovery.go:92-118`），不能自行假定与 Mayfly 保存的服务地址相等。共享应用还会改变 audience（`object/token_jwt.go:677`）。
- 用户主键为 owner/name，`Id` 是普通索引（`object/user.go:57-70`），按 owner 和 Id 查询使用单条 `Get`（`object/user.go:655-669`）。这不足以单凭查询结果证明该组织内 subject 唯一。
- `/api/get-users` 分页的计数和数据分开读取（`controllers/user.go:86-126`）；既无快照令牌，也无涵盖整个目录的单调版本。分页期间等数量增删可维持总数不变，仍产生混合视图。
- Mayfly 的 `userSourceID` 优先 uuid，再取 id，最后回退对象名（`server/internal/casdoor/infra/client/client.go:320`）；现有快照未保留该字段来源，不能从 SourceID 反推签名令牌中的 sub。分页器检查总数变化及重复 ID（`server/internal/casdoor/application/directory_reader.go:21`），但这些检查不能证明快照原子性。`ReplaceUsers` 的本地事务只保证本地替换，不能证明上游采集一致（`server/internal/casdoor/infra/persistence/snapshots.go:85`）。

接入前需分别取得并验证：现场部署版本及该版本受信 issuer、audience 和签名密钥；具备授权范围及完整性的目录能力；与令牌 sub 一致且在授权范围内唯一的原始用户 ID；可防并发更改的上游快照版本或等价一致性证明；本地持久化与对应来源版本、权限状态和登记事务中的同步重验。缺任一证据即拒绝登记。已验签的 OIDC 登录证明只能证明该主体持有一次有效登录凭据，不能自行证明目录完整性、授权范围或用户映射唯一性。
