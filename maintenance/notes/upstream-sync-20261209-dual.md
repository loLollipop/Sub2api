# 双源选择性同步（2026-12-09）

本轮完成本地源码同步，分支为 `sync/dual-upstream-20261209`，基线 HEAD 为 `5aea04ce92e13c610e8d0f4904f0f1b98579a1e5`。同步阶段个人 VERSION 保持 2.1.81，未 commit、push、发布或部署。用户随后授权提交 GitHub 并更新部署，个人发布版本推进至 v2.1.82。四份用户原有测试保持逐字节不变。

## 正式来源和盘点

| 来源 | 前检查点 | 本轮正式检查点 | 发布时刻（北京时间） | 范围 |
| --- | --- | --- | --- | --- |
| `Wei-Shaw/sub2api` | v0.2.27 / `4f41f253f4422753ce7ba16f7ad7ab5d0bdf05e5` | v0.2.28 / `aa5d53fe81509314f371d53e3b3aa6495ac88b00` | 2026-12-07 17:49:17 | 239 个提交、461 个变化路径、2 份新增 SQL |
| `kiss-kedaya/sub2api` | v2.4.35 / `74ba098c1d925bc6b6a4d08e0a3da5b1ee3c9f56` | v2.4.43 / `613c0ee25e9e364406358afb2a842561cafb37ac` | 2026-12-08 19:42:48 | 50 个提交、1,116 个变化路径、27 份新增 SQL |

版本、draft/prerelease 状态与发布时间通过 GitHub Releases API 确认，并核对正式 tag 的实际 commit。未发布 main 仅记录观察值，未导入。原版范围包含 Composite/Ollama 长期功能分支的整合历史，239 个提交不等于 239 项需要重新实现的本地功能。

[原版逐提交清单](original-selection-ledger-20261209-v0228.json)和[二改逐提交清单](fork-selection-ledger-20261209-v2443.json)保留全部提交、路径与决定。采用片段核对了实现、调用方和回归；其余组按主题/模块分类，未逐行审计。检查点表示选择性处理记录，不表示完整合并或完整安全审计。来源记录与更新检查服务中的常量、测试一并推进。

## 采用的行为

| 修复 | 来源 | 本地适配 |
| --- | --- | --- |
| 自定义 Key 不泄露存在性 | 原版 `c678e772af` | 格式非法、已存在、插入唯一约束竞态均返回相同 400 / `API_KEY_UNAVAILABLE`。内部仓库仍使用 `ErrAPIKeyExists`。本地进一步统一三类失败的限流计数，避免通过计数差异探测；不记录原始 Key。保留自动生成、用户/IP 校验和多分组路由。 |
| SSE reader panic 恢复 | 原版 `cad3805f16`、`a70cfcdc22`；二改 #958 | 异步 scanner 把 panic 转成固定内部错误，先通知 owner 再关闭 channel；保持 scanner 退出同步和缓冲区归还。日志只记固定消息、账号 ID 和调用栈，不记录任意 panic 值。panic 不作为账号故障或可重放信号；成功终态与已观察用量保留。 |
| GLM 三档低推理强度 | 原版 `bbe23f7578`；二改 #960 | GLM-5.3 Flash/FlashX、5.3 后缀及 GLM-5.4 家族保留原生 `low`。沿用本地 `z-ai/`、`zhipuai/` 前缀识别，实际模型 ID、无偏好时的默认行为、显式 token/thinking 限制不变。 |
| JSON 误标 SSE 的透传修复 | 原版 `02b4054f57`、`29965f0650`、`7586a4ecfb`、`05dac58962` | 普通路径已有按实际 body 判断的实现；补齐透传路径，完整 JSON 保留 usage 并返回 JSON media type。透传中无 usage 的有效 JSON 仍按 JSON 返回；普通路径原有的缺失 usage 验证与请求级 failover 保留，不照搬来源测试的旧桥接语义。真正 SSE 继续转换。双路径覆盖显式零、缺失 usage、带 `data:`/`event:` 的文本和实际 SSE。 |
| 取消来源隔离（限定路径） | 二改 #956、#977、#980 | 三个 HTTP transport error handler 仅在 caller/Gin request context 确认同类取消/超时后归为客户端断开。上游独立取消仍允许既有账号切换，不因瞬态错误停调度。Responses scanner 将上游独立 `context.Canceled` 转成不包装该值的内部 sentinel，保留真实部分用量；插件已发出的请求仍不重放。保留持久故障、自定义错误码及 DeepSeek 直连短冷却策略。 |
| 显式请求 ID 头大小写兼容 | 二改 #979 / `6ad88a2449` | 先精确键、再规范键、最后确定性大小写扫描，并取首个非空值。仅读取账号显式配置的头；未配置不采集、WS 不落 HTTP 请求 ID、128 字节 UTF-8 截断规则不变。未加入自动探测或额外上游请求。 |

## 已覆盖、冲突和延期

- 本地 DOMPurify 已为 3.5.1、vue-i18n 已为 11.4.25，package 与 lock 对应；不重新解析依赖。
- Gemini `/v1beta/models` 本地聚合多个分组/上游目录及投影模型别名。原版单上游 `pageToken` 不能代表该聚合，分页改动延期；保留当前认证参数过滤和分组模型白名单。
- 取消来源修复仅覆盖表中三个 HTTP transport handler、Responses scanner 与已发送插件错误边界。Gemini native/Messages/Chat、Anthropic/Bedrock/Antigravity 和 WS 等其余 body-read/错误返回链仍需逐链核对，不能把本轮描述成“全协议取消修复”。不导入不完整流估算计费、输出估算、封顶估算或免单策略。
- 二改 #972 的 72 文件安全合集延期。对比确认 WS 入口已有本地通用重复字段/case-variant 保护，保留该实现；备份 SQL 本地有 streaming lexer 与进程终止保护，但这不等于覆盖来源新增的服务端 builtin、routine/control 边界及 DDL 限制。本轮未移植这些限制，也未宣称其余 step-up、auth、SSRF、SSE 片段已覆盖。支付/分站片段继续排除。
- Composite/Ollama 统一路由及批量调度、并发槽、RPM、quota cache/429、WS continuation/window、Vertex/Gemini history/PDF/Responses state、模型目录和 Codex metadata 更新延期，需先与本地凭据去向、Key/会话隔离、显式限制和工具历史契约对齐。保留现有原生平台实现，不整包替换。
- gzip/zstd、损坏 gzip 自动重放、大体积多模态重试、自动 cache_control、Kimi 网络媒体内联、新 sig-self header、DeepSeek Safety API、MiniMax M4 价格/强度链、自动价格同步均延期。状态性缓存/rollup/数据库查询及 dashboard/date/live-refresh、monitor 可见性和整站 UI 过渡另行验证；本轮没有新增运行时网络能力或新价格。
- 团队、分站、RBAC、账本/预占/支付/crypto、SEO/IndexNow 与已移除 canvas 继续排除。全部来源新增 SQL 均不导入。

## 验证与保护

最终服务回归共 868 个顶层测试、1,697 项测试及子测试通过，0 失败、0 跳过。范围覆盖 API Key 创建/限制/多分组、GLM 参数、HTTP 传输错误、Responses 流式/非流式/透传、实际用量与错误隐私、WS 断开、DeepSeek 推理及来源检查点。Windows 上 `CGO_ENABLED=0 go build ./...` 通过；这是源码编译检查，未生成带前端 embed 的发布包。

全 service 包启用 unit tag 的静态检查报告 79 处既有测试诊断，分布于 46 个测试文件；这些文件与 HEAD 的内容核对一致，没有生产代码诊断。本轮未修改这些无关文件。最终 backend diff（含新增测试）的增量静态检查通过，0 issues；全包 unit 静态检查仍按上述失败结果保留，不能描述为全部通过。

扩大回归暴露并修正了透传复制的旧 SSE Content-Type 抢先保留的问题；相关测试同时保留普通路径缺失 usage 的校验/failover、透传接受缺失 usage，以及普通 Responses 自动补 created_at 的既有行为。旧取消测试改为真正取消 caller/Gin request context，保留其“真实客户端断开不切换、不停调度、不记 Ollama 活动”的断言。用户四份原有测试不在这些修改中。

427 份保护文件全部保持基线 SHA-256，包括四份用户原有测试、Go modules、依赖锁、SQL、部署文件、价格/倍率、首页和个人 VERSION。HEAD 与暂存区保持基线；`git diff --check` 通过。仓库敏感扫描器检查跟踪文件和新增未跟踪文件，共 5,444 个文件，0 发现。

前端源码未变，因此不重新安装依赖、不重建界面，也未运行浏览器交互验收。本轮未运行全仓库测试、真实 PostgreSQL/Redis/SDK/厂商网络集成、Linux 原生运行、race、依赖漏洞在线查询或持续 fuzz；本地结果不替代这些验证。

诊断目录为工作区 `development/diagnostics/sub2api-dual-sync-20261209`，包含来源 API 元数据、完整增量、初始状态、各命令结果、既有 lint 诊断与文件一致性证据。最终验收索引见该目录的 `final-acceptance.json`。

## 后续发布授权

用户授权发布 v2.1.82。同步阶段验证作为源码回归证据保留；发布阶段另行核对冻结依赖构建、精确提交的 branch/PR/main CI、安全扫描、自有 Release/GHCR 与 SHA-256。生产环境在数据库及配置备份、实际隔离恢复、新旧二进制只读迁移检查通过后受控切换，并保留旧程序和私有备份。四份用户原有测试不纳入提交。最终发布及生产验收另存工作区 `development/diagnostics/sub2api-release-v2182-20261209`，发布说明见 [v2.1.82](../../docs/release-notes/v2.1.82.md)。

发布阶段全量 unit CI 发现旧 OpenAIResponseFlush 用例只让上游 reader 返回 context.Canceled，却断言为客户端取消。补齐两种来源的回归：独立上游取消仍刷新已观察残留输出，返回独立错误；真实请求 context 取消保留客户端断开标记。生产代码不变，四份用户原有测试继续排除。初始失败日志与修正验证一并保存在发布证据目录。
