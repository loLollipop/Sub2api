# 服务端 GPT-6.3 Astra 目录修复与 v2.5.21 选择性同步

普通 `GET /v1/models` 的 OpenAI 默认目录由 25 项补为 26 项，加入 `gpt-6.3-astra`。该模型此前已有成功调用记录，但服务端内置列表缺项；透传账号和未配置映射的账号因此无法通过目录发现它。现有账号映射、分组白名单和自定义 Codex manifest 继续决定各自的可见模型。

本轮只修改本地工作树，个人 VERSION 保持 2.1.84；没有 commit、push、发布或服务器部署。

## 来源与范围

| 来源 | 前次正式检查点 | 本轮正式检查点 | 增量 |
| --- | --- | --- | --- |
| Wei-Shaw/sub2api | v0.2.30，`bbdd6de93857a7c3c1a678488f9a963ba4406896` | 保持 v0.2.30 | 没有新增正式版本 |
| kiss-kedaya/sub2api | v2.5.18，`93e7462ae2e17fbc5d74951011aa857d6a2dca9a` | v2.5.21，`39d28d92c0ff62fb8bd95eeb9998a0ccb0c230fc` | 18 个提交、329 个路径、12 份新增 SQL |

GitHub release API 返回两者均为非 draft、非 prerelease 的正式版本，源发布时间分别为 `2026-12-17T09:22:25Z` 与 `2026-12-19T02:13:59Z`；这是来源 API 元数据，不作为本轮操作日期。原始响应、源补丁和验证日志保存在工作区诊断目录 `development/diagnostics/sub2api-models63-sync-v2521`。未发布 main 仅观察，不导入。

18 个提交及全部变化路径见[逐提交清单](fork-selection-ledger-models63-v2521.json)。选择 1 个生产修复提交，排除 12 个发布记账或未启用模块提交，1 个 Nuxt UI 修复不适用于本地，4 个跨模块修复延期。所选生产代码、调用方和相关回归已检查；延期部分按主题和模块分类，未逐行审计。来源检查点表示完成选择性审阅，不表示整包合并。

## 修复与适配

1. 从旧来源历史 `5b4b67da68ea4fd92fe8f9a4a81395b9a32d4d16` / `d959b8b57c4e9214addf770f3f00e28412644c89` 只提取 `DefaultModels` 中的 GPT-6.3 Astra 条目，保留来源 ID、创建时间和显示名。通过真实 handler 检查普通无映射、透传、透传残留映射、白名单选择/排除及账号映射限制。没有给它编造价格、上下文、推理或音视频能力，也没有导入完整 GPT-6.3 功能组。
2. 适配二改 `5490a3cc9f19298a75ce9e7420a3d0be6cc9b193`（#1300）：Anthropic 平台账号不再预先删除空签名/缺失签名 thinking，签名 400 不降级重试；Forward 和 count_tokens 共用的平台判断保持一致。其他平台继续遵守原有模型协议族规则，本地 DeepSeek 历史 replay placeholder 调用保留。真实 API Key/OAuth 出站回归验证 thinking 保留、返回 400 且只请求一次。
3. 同一来源提交：Vertex beta 白名单接受 `compact-2026-01-12`；Bedrock 原生和 CC 兼容请求按最终 beta 决定是否保留 `context_management`。compact 或 context-management beta 获准时保留，缺失时剥离；CC 兼容的非 Anthropic 平台仍剥离该字段。验证实际 Vertex 出站请求、Bedrock 请求准备和渠道 CC 兼容入口；body 中单独声明的 beta 不扩大既有 header 能力授权。`fallbacks` 和 `fallback_credit_token` 仍遵守本地不支持时剥离的规则。

## 延期与保留

- `7a3b8a26d` 渠道/模型广场限制需要一起适配渠道缓存、未过滤目录和本地别名/显式空列表契约，未直接覆盖。
- `a18e96cef` 非正 group_id 校验改变本地既有规范化行为，原子路由更新又涉及 repository；分站 SSE 和提现部分具有独立模块依赖，整组延期。
- `b911f2951` 读取时拆分错误重试归属和 `39d28d92c` 请求级失败/粘性隔离涉及日志、调度和 HTTP/WS 状态机，保留本地现有行为，后续专门验证。
- 原生 cryptopay、Solana、提现/新账本、分站、PG18 迁移和 Nuxt UI 均未导入，12 份新增 SQL 全部排除。原版未发布 main 不导入。
- 保留真实终态/已观察部分用量计费、价格/倍率、Ent、原生路由、本地主题、部署配置、Go 依赖和四份用户原有测试。历史完整 GPT-6.3 功能组的延期，仅解除本次目录条目切片。

## 验证

使用 Go 1.27.5、Windows/amd64、`CGO_ENABLED=0`、`GOFLAGS=-mod=readonly` 和 `unit` 标签。OpenAI 包完整测试、模型列表 handler 及 thinking/signature/Bedrock/Vertex/count_tokens 等选定回归合计 305 个顶层测试通过，1,154 项测试及子测试通过，最终范围 0 失败。3 个原有 Gemini 目录用例保留既有显式 skip，原因是来源的按平台筛选与本地按实际账号列目录契约不同。两份带 `unit && billing_audit_deferred` 的用户 Gemini 测试未启用额外标签，不计入通过数。

初次新增的 body-only beta 用例错误地假设其可以授权 header 控制的 `context_management`；检查 `ResolveBedrockBetaTokens` 和实际请求构建后，按既有最终 header 能力判定修正该断言，没有扩展生产授权行为。Bedrock CC 和来源检查点的定向重跑全部通过；其余输入未变的有效结果直接复用。初次失败和重跑日志均保留。

`go build ./...`、`go mod verify` 通过。golangci-lint v2.14.0 对变更生产代码执行 `--new-from-rev=HEAD --tests=false` 增量分析，0 issues；`go test` 保留默认 vet。Go 格式、`git diff --check` 和敏感信息扫描通过。运行时来源检查点与来源锁同步，并通过一致性测试；原版记录保持 v0.2.30。

初始 5,460 份文件中，明确修改 16 份、新增 5 份，其余 5,444 份逐字节保留，包括四份用户原有测试、前端、SQL/Ent、Go 依赖、价格/倍率、个人 VERSION 和部署配置。HEAD 和 Git index 保持基线，没有暂存内容。逐文件保护核验、测试汇总和最终验收分别记录在诊断目录 `final-preservation.json`、`test-acceptance.json` 和 `final-acceptance.json`。

未运行全仓库测试、真实厂商请求、PostgreSQL/Redis 集成、Linux/race、前端构建或带前端 embed 的发布制品验证。本轮没有生产操作，线上模型目录须部署后才生效。


## 后续发布授权

用户授权提交 GitHub 并更新服务器，个人发布版本推进至 v2.1.85。前述同步阶段的范围与验证证据保留；发布阶段增加精确提交的 CI/race、Release/GHCR、制品 SHA-256 和数据库/配置备份实际恢复验证，再受控切换现有服务。四份用户测试仍排除提交。内容见[发布说明](../../docs/release-notes/v2.1.85.md)，最终验收保存在工作区 `development/diagnostics/sub2api-release-v2185-models63`。
