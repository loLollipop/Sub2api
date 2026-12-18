# 双源 v0.2.30 / v2.5.18 选择性同步

本轮选入 8 组后端修复，保留本地原生协议、真实终态/已观察部分用量计费、价格和 0.15 倍率、Ent、Vue/shadcn 主题及四份用户原有测试。个人 VERSION 保持 2.1.83，仅修改本地工作树；没有 commit、push、发版或服务器部署。

## 来源和检查点

| 来源 | 前次检查点 | 本轮正式版本及提交 | 增量 |
| --- | --- | --- | --- |
| Wei-Shaw/sub2api | v0.2.29，`b0d97176144fddc6e860a011bb43e10397650165` | v0.2.30，`bbdd6de93857a7c3c1a678488f9a963ba4406896` | 99 个提交，163 个路径，0 份新 SQL |
| kiss-kedaya/sub2api | v2.5.1，`b625d7926ca4827d39d9728a70cbfc6287822497` | v2.5.18，`93e7462ae2e17fbc5d74951011aa857d6a2dca9a` | 129 个提交，1,397 个路径，23 份新 SQL |

GitHub release API 已确认两者均为非 draft、非 prerelease 的最新正式发布，发布时间分别为 `2026-12-17T09:22:25Z` 和 `2026-12-18T04:42:12Z`。来源提交、增量、API 元数据和 main 观察值冻结在工作区诊断目录 `development/diagnostics/sub2api-dual-sync-20261218`；未发布 main 不导入。

逐提交记录见[原版清单](original-selection-ledger-20261218-v0230.json)和[二改清单](fork-selection-ledger-20261218-v2518.json)。全部提交与路径完成盘点；选中切片及本地调用方进行了代码审查和回归验证，其余按主题和模块分类，延期项未逐行审计。检查点推进不表示整包合并或安全全覆盖。

## 选入内容

1. 原版 `baabe595d0`：全局 OpenAI compact 模型只用于 OpenAI 账号或明确支持该别名的其他平台账号，避免把 OpenAI 模型发给 DeepSeek/Kimi/智谱。账号级 compact 映射、通配规则和本地退休模型保护保留；测试覆盖解析及实际重试准备路径。
2. 原版 `b3cdc293f6`：Anthropic Vertex service-account 的 `count_tokens` 在获取凭据、出站和账号处罚前返回 404，避免把 Google token 发到 Anthropic。Sonnet 5.5 非法参数仍优先返回 400。其他平台 service-account 保留本地凭据拒绝行为；Gemini 在这个 Anthropic 服务入口仍返回 502/upstream_error，没有沿用来源测试的 404 假设。
3. 原版 `f4b550f2e5`：合并 `allOf.required` 时保留既有顺序，对新增项排序，使重复规范化后的请求和缓存前缀稳定。
4. 原版 `826ff2a70b`：Anthropic 的 code execution、web fetch、advisor、tool search 等已知服务端工具不转换成 Chat 客户端函数；仍支持无 schema 的 computer/bash/editor 和自定义客户端工具，工具选择按转换后的工具集校验。
5. 原版 `3c7625de07`：最后一条 user 及其后 system 消息中的 Claude Code 压缩提示使用 5m cache TTL；早先轮次、无 user、对象属性和嵌套 tool_result 不扩大识别范围，普通请求仍使用既有 1h 策略。识别已接入原生、透传及 Chat/Responses 转换共用的生产 TTL resolver；仅对继承全局 1h 注入的请求降为 5m，Key 显式 1h/5m/off 仍优先。
6. 原版 `c4032085a8`：官方 Gemini API Key 的 429 可识别毫秒/微秒/纳秒重试提示，绝对截止时刻向上取整，采用来源 15 分钟上限。每日配额和结构化重置优先，第三方与 Vertex 保留本地独立的 quota/retry 策略。
7. 原版 `8545aa1164`、`f1394d5201`：智谱 Coding Plan 优先使用错误文案明确声明的额度重置时刻，按固定 UTC+8 解析，只接受未来 35 天内的值，写库失败继续使用原有快照路径。Kimi overloaded、智谱访问量过大按频控识别；额度文案、近耗尽/缺失快照、余额不足、池模式和自定义错误码优先级保持原状。
8. 原版 `f80c277123`、`47f4f412d9`：Chat 非流式拒答保留为 Responses refusal part，支持文本与拒答同时存在；非流式及流式的 `content_filter` 转为 `incomplete/content_filter`，不再把 reasoning-only 结果补成普通回答。本地已有的同一 message 内 text/refusal part 索引、事件序号、wire 字段和实际用量继续使用，未替换成来源的独立 refusal item 状态机。

二改 `e89c05b77b`（#1278）仅选 compact 平台保护；`8bd427ae8d`（#1277）仅选上述 Vertex、schema、工具、TTL、Gemini 和国产供应商 429 伴随切片。两个复合提交中的其余内容仍延期，不把整个提交标记为已实现。

## 保留和延期

- Gemini 模型发现继续按当前账号的真实上游目录和映射投影，保留别名及元数据，不采用来源的“仅选无映射账号”策略。本地没有造成 additional_tools WS ID 问题的 HTTP UUID 压缩器，不为此引入新的 HTTP 改写能力。
- 二改用户分组弹窗的新鲜 allowed_groups 加载、非 Anthropic 模型默认目录、流式 ID/缓冲重构各有独立的本地交互或协议契约，明确延期；没有宣称这些问题已修复。来源旧分组压缩模块本地不存在；quality_provider 原生 SQL 修复属于尚未导入的 Ent 迁移。
- 保留真实终态/已观察部分用量策略；Anthropic 断连非流式计费、部分 SSE 中断归类、WS/HTTP 会话粘性、自动额度重置、账务/缓存状态机及 GPT-6.3 整组能力留待专门验证。不加入估算断线收费、静默裁剪输出上限、主动能力探测或 gzip 自动重放。
- 二改 #1211/#1219/#1220 等 JSON 递归/内存、认证、OAuth/Vertex 缓存隔离和 SSRF 安全合集未整组适配。来源 shallow scanner/body index 模块本地不存在，需要连同入口和递归消费者审查；本轮 count_tokens 凭据去向修复不覆盖这些独立风险。
- Ent→SQL、服务拆分、统一 streamengine、新账本/预授权、团队/分站、原生支付/crypto、工单、无限画布、Nuxt UI 改版和 files/video_read 执行链未导入。23 份来源新 SQL 全部排除，本地迁移、依赖、前端和部署配置保留。

## 验证和保护

协议包回归通过 609 个顶层测试、1,238 项测试及子测试；服务层选定回归通过 189 个顶层测试、478 项测试及子测试。合计 798 个顶层、1,716 项测试及子测试，最终范围 0 失败、0 跳过。覆盖 compact 映射/重试、Vertex 提前拒绝与 Sonnet 校验顺序、TTL、Gemini 冷却/模型目录、国产供应商 429、refusal wire/事件序号/内容索引、content_filter 与实际终态用量。

使用 Go 1.27.5、Windows、`CGO_ENABLED=0` 和只读依赖执行 `go build ./...`、`go mod verify` 通过；没有生成带前端 embed 的发布制品。golangci-lint v2.14.0 对变更的生产代码执行增量分析通过，`--tests=false`。新测试已实际执行，`go test` 保留默认 vet；未把生产 lint 表述为 unit 静态分析通过。

适配过程中的测试调用签名、JSON 字段顺序断言和 Gemini 返回码假设已修正；初次 lint 还发现旧 TTL 包装器没有生产调用，现已把识别接入共享生产 resolver，并验证实际出站 TTL 和显式 Key 模式优先级，原失败日志保留。协议包结果复用已通过且输入未变的测试；服务层修正后重跑受影响用例、相邻 Gemini reset parser 及 TTL/缓存/跨协议出站回归，其余有效结果复用。TTL 适配后再次完成后端编译和增量 lint；依赖未变，复用已通过的模块完整性校验。两份用户原有 Gemini 测试带有 `unit && billing_audit_deferred` 标签，本次没有启用该额外标签，不计入通过数。

5,450 份初始文件中，明确修改 22 份，新增 9 份；其余 5,428 份基线文件逐字节保留，包括四份用户测试、前端、SQL/Ent、Go 依赖、价格/倍率、个人 VERSION 和部署配置。HEAD 与 Git index 字节保持基线，没有暂存任何改动。同步说明、来源锁和两份完整 ledger 均已更新。`git diff --check`、Go 格式和敏感扫描的最终核验见诊断验收文件。

未运行全仓库测试、PostgreSQL/Redis/厂商网络集成、Linux/race、前端安装构建或发布制品验证；没有生产操作。最终索引为诊断目录 `final-acceptance.json`，逐文件保护结果为 `final-preservation.json`，测试汇总为 `test-acceptance.json`。

## 后续发布授权

用户随后授权提交 GitHub 并部署服务器，个人发布版本推进至 v2.1.84。上述同步阶段的测试和保护证据保留；发布阶段另行核验精确提交的 branch/PR/main CI、自有 Release/GHCR 与制品 SHA-256。数据库及配置备份、实际隔离恢复、新旧程序只读迁移检查通过后，受控切换现有 systemd 服务。四份用户原有测试保留在本地并排除提交。发布说明见 [v2.1.84](../../docs/release-notes/v2.1.84.md)，最终制品和服务器验收证据保存在工作区 `development/diagnostics/sub2api-release-v2184-20261218`。

发布 CI 发现运行时上游提醒检查点仍停留在前轮正式版本，与已更新的来源锁不一致。已将 `update_source_baselines.go` 的二改及原版正式版本、提交同步至上表，更新对应断言并运行来源一致性、更新提醒及缓存回归；不改变来源选择、下载或安装策略。新增 refusal 测试的 JSON 解码类型断言也已修正，并通过相关测试及增量 lint。初次失败日志保留在发布诊断目录。
