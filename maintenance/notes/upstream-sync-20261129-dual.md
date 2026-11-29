# 双源选择性同步（2026-11-29）

## 固定来源

- 个人基线：v2.1.76，`c5a9493ac79317788153472be25c00a2bf1006bf`；工作分支 `sync/dual-20261129-v2411-v0226`。
- 二改 `kiss-kedaya/sub2api`：正式 v2.4.5（`1e242d7a64c02d93f4f0c68023a436b99c3e8c16`）至正式 v2.4.11（`7ccf32091154c40f032a18261aa63b7c8b48d4aa`），26 个提交、508 个变化路径。
- 原版 `Wei-Shaw/sub2api`：正式 v0.2.25（`348997267d756eab5729bb6b78a275a15d18796a`）至正式 v0.2.26（`9494105c7e350937a61bd78b3f913a5a10867f58`），78 个非 merge 提交、201 个变化路径。
- 未发布 main 仅记录观察值：二改 `94ba52b1714b1565cedacf0ba5382633e91e8aa1`，原版 `f53641e53c8da5efd959595c1eac696bdc0a3a57`；未导入其未发布差异。

完整提交及路径盘点见 `fork-selection-ledger-20261129-v2411.json` 和 `original-selection-ledger-20261129-v0226.json`。已采用切片核对了实现、调用方和相关测试，延期模块未声称逐行审计。检查点表示选择性审查范围，不表示全量合并。

## 二改采用范围

1. **Anthropic 错误与消息 ID**：Messages 路径 API Key 认证失败返回 Anthropic `authentication_error` envelope；Chat→Anthropic 的流式与非流式 ID 统一为 `msg_`。保留其他协议认证响应、本地 provider 范围内的 call ID 规则和 400001 财务分类。
2. **备份恢复**：适配 SQL lexer，覆盖引号、注释、dollar string、COPY stdin 和 psql 元命令等边界。扫描拒绝或读取失败时先 cancel/kill psql，再关闭输入，避免已写入的合法前缀因 EOF 提交。保留 Dump advisory lock、`commandContext`、reader release，以及原有 BackupService/schema/加密约定。
3. **图片验证**：b64 解码和下载继续受字节上限约束；仅接收实际可解码的 PNG/JPEG/WebP/GIF，先检查尺寸再完整解码，拒绝 SVG、伪图片、截断/损坏数据及超限尺寸。单边上限 16384、总像素上限 64×1024×1024；拒绝短式、整数、八进制/十六进制等非规范 IPv4 URL 主机。保留原有代理感知下载、私网解析与重定向防护。
4. **Ops WebSocket IP**：默认复用服务端可信代理解析；显式 Ops 配置按可信链从右向左解析，合并重复 XFF 字段，遇到畸形 hop 回退 TCP peer。共用默认 IP parser 同步修复重复字段边界。保留既有 Origin/Host 检查。
5. **用量隐私和有效性**：普通用量及在途 DTO 不再包含 `account_id`，管理员 DTO 保留；`/v1/usage` 的 model stats 不再序列化内部 `account_cost`。quota、钱包和订阅模式的 `isValid` 同步反映 Key 状态、有效期和 Key 额度耗尽情况，不改变既有余额/订阅计费计算。
6. **现有 Vue 界面适配**：搜索框加入 autofill/search 属性；在途用量面板允许纵向滚轮链至页面。普通用量类型、共享表格调用方和开发 fixture 随隐私 DTO 调整。

## 原版采用范围

- **协议转换**：保留 Anthropic URL 图片；Responses length 截断以 `response.incomplete` 收尾；无 index 的并行 tool call 保持独立；Responses arguments 接受原始 JSON 对象。只对精确 HTTPS AI Studio 主机补缺失的 Gemini 历史 thought signature，保留已有签名和其他上游请求字节。
- **Gemini 真实用量**：缺失、null、空对象 metadata 不擦除已观测计数，显式零仍是权威值，同时识别 cache-only/image-only 计数。收集 SSE 为非流式响应时，正文 metadata 和 ForwardResult 使用同一份最新实测用量，覆盖 native/Chat/Messages 共用收集路径；不改本地真实终态计费原则。
- **审核与身份流程**：Anthropic `source.url` 图片进入现有审核输入提取；OAuth 首次建号始终显示并提交后端要求的邮箱验证码，不受普通注册邮箱开关影响。
- **刷新与显示**：Gemini 非敏感配额 tier/endpoint/project 信息进入 usage refresh key，旧调用方可继续不提供 credentials；长配额标签用最小宽度避免覆盖进度条。Claude/Gemini 普通行刷新本地已有覆盖。
- **调度与采样**：最终一次同模型有效 reset 更新 cooldown，包括不再适合原地重试的长 delay；capacity、credits 优先和本地财务规则保留。Chat 与 Responses 两条 Claude 转换链在 2xx OAuth/setup-token 响应上采样现有订阅窗口，覆盖流式与非流式，不改变 API Key 路径和计费用量。

原生 Anthropic message_start 输出用量、相邻 assistant 合并、compact SSE committed-byte 统计、用户 DTO Localized 及 Chat-only tools failover 本地已有对应实现；清单记录为已覆盖，没有重复移植。

## 明确延期与保留

- 分站、域名与 owner pricing，监控订阅、锚定日配额、新账本/合并计费 CTE、retention/outbox 和迁移 350–368 均未导入。性能池化、单遍请求扫描和零拷贝改写需按本地字节所有权、重复字段拒绝、原生路由及计费契约单独做等价性与基准验证。
- #732 仅采用上述 SQL 恢复及图片切片，#733 仅采用 Ops IP 相关切片；对象存储 Endpoint 设置、审核存储凭据 origin 绑定、billing probe、OIDC 出站 HTTP 安全及缺失的 managed-channel/captcha 等不在本轮采用范围。它们需要更完整的安全 client/dial helper 和本地授权私网 endpoint/代理兼容适配，不宣称整体出站 HTTP 安全改造已完成。
- 完整 MFA/Passkey/recovery/revocation、uak_、retired crypto 和上游全站主题不整组引入。保留个人主题、原生路由、真实用量/部分终态计费、价格/倍率、Images API/批量生图/分组能力，无限画布继续移除。
- 原版 Kimi 新目录/价格、fractional quota、工具名跨 delta 恢复、sticky CAS、transport recovery、QUOTA_EXHAUSTED 切号、MCP XML flag、thinking token breakdown、moderation queue 优化及独立 UI/报表组有逐提交延期。没有将这些描述为已覆盖。
- 原版 OpenCode UA/session-hint JSON 修复依赖本地没有的请求改写框架；本地仅在精确 HTTPS opencode.ai 转发 session header，不为这两个修复引入整套框架。
- 原版最终提交撤回强制 checksum，本地仍保留安装更新前的强制校验。个人 VERSION 保持 2.1.76，原有 SQL、依赖、部署/生产配置及四份用户测试保持不变。

## 验证与交付

后端定向回归去重后共 918 个顶层测试、1940 项测试及子测试通过，包含协议全包、用量/隐私/认证、图片与代理、SQL 恢复、重试/财务、Claude 两桥采样和检查点一致性。前端 21 个文件共 381 项测试通过，包含开发预览 35 项；Vue/TypeScript（应用及 dev）、受影响文件 ESLint、语言键、Vite 生产构建和控制台资源检查通过。各轮重叠按包/测试名或完整测试文件去重，没有直接累加测试轮次。

受影响后端包的完整 golangci-lint 检查通过，包含新增文件和相关测试，沿用仓库现有配置；最终源码 Linux amd64 embed 构建通过，包含上述生产前端。保护核验确认四份用户原测试、全部 331 份 SQL、四份依赖文件、个人 VERSION、部署文件、HEAD 与暂存内容保持不变。已跟踪源码 5328 份及未跟踪文件的敏感信息检查、Go 格式和 diff 空白检查均通过。

最终检查结果及去重测试统计记录于工作区 `development/diagnostics/sub2api-dual-sync-20261129/final-acceptance.json`。该目录保留来源对象/完整 diff、逐提交盘点、修复前失败复现、回归日志、浏览器截图和文件保护核验；验证二进制仅用于本地构建检查。

浏览器使用实际生产前端与本地模拟 API，验证 1440px/390px OAuth 发码及建号请求、在途面板 mouse wheel 滚动和允许纵向传播的实际样式；无页面异常、外部请求或真实厂商请求，已查看实际渲染。SQL 恢复使用真实子进程测试合法传输及拒绝/读取失败时 EOF 前终止，未执行真实 PostgreSQL/psql 恢复；未运行生产 Redis 集成、付费模型请求、race、持续 fuzz 或 Linux 原生运行。测试通过范围不包含以上延期模块。

仅修改本地工作树，未 commit、push、发版或部署。

用户随后授权提交 GitHub 并更新部署，个人发布版本推进至 v2.1.77；同步阶段验收和未发布状态记录保留。正式 PR/CI、制品身份、备份实际恢复及生产切换验收另存于 `development/diagnostics/sub2api-release-v2177-20261129/`。
