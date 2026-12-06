# 二改 v2.4.35 选择性同步（2026-12-06）

本轮仅完成本地源码同步。个人 VERSION 保持 2.1.80，原版正式检查点保持 v0.2.27；没有 commit、push、发布或部署。工作分支为 `sync/upstream-20261206-v2435`，HEAD 保持 `db737f14d50f577c56db672540142bfa71a6bcca`。

用户随后授权提交 GitHub 并更新部署，准备发布个人 v2.1.81；采用 PR、精确提交 CI、自有 Release/GHCR、数据库备份实际隔离恢复、新旧二进制只读迁移检查及受控切换流程。本轮无新增迁移，四份用户原有测试继续排除提交。发布说明见[个人 v2.1.81](../../docs/release-notes/v2.1.81.md)，最终生产验收另存发布证据。

## 正式来源

二改 `kiss-kedaya/sub2api` 从 v2.4.24 / `9103943bfe6f09c215c99c29b50c60c8bba97d5a` 推进至正式 v2.4.35 / `74ba098c1d925bc6b6a4d08e0a3da5b1ee3c9f56`。正式版于北京时间 2026-12-06 03:39:24 发布，范围为 84 个提交、1,237 个变化路径。15 份新增 SQL 全部排除，未发布 main 不导入。

全部提交、路径和决定见[逐提交清单](fork-selection-ledger-20261206-v2435.json)。盘点覆盖全部提交和路径；采用片段检查了实现、调用方及测试。延期组未逐行审计，检查点不代表整包合并或完整安全审计。

## 采用范围

| 来源 | 本地结果 |
| --- | --- |
| #836 / `00dd01531721` | 监控 endpoint 检查和实际 socket 拨号复用本地公共 IP 规则，覆盖保留段、组播、IPv6 过渡地址和元数据地址；主机名统一大小写、空白和末尾点。保留原有 DNS 解析与连接绑定。 |
| #840 / `a5a33cebcf45` | OpenAI 兼容流转 Gemini 时增加空闲心跳，仅在确认上游 HTTP 200 SSE 后启用；HTTP 429、取消、错误和已观察用量继续按本地契约处理。 |
| #868 / `9992ca528598` | DOMPurify 从 3.4.17 升至 3.5.1，dependency、override 和对应锁定项同步。其他依赖解析、SheetJS integrity 和本地更严格的 follow-redirects override 保留。 |
| #869 / `bb3d8a2a4af8` | 默认上游空闲连接超时从 90 秒降至 45 秒，配置、两处连接池默认值及示例同步；显式配置仍优先。错误自动重试片段未采用。 |
| #884 / `649d970a436e` | Markdown 自定义页移除 iframe、嵌入文档、表单控件、SVG 和危险属性，保留标题目录、代码复制及图片。CSP nonce 生成失败时移除占位符并保留来源限制，空来源变为 `'none'`。独立配置的 iframe embed 模式和既有 API headers 保留。 |
| #906 / `50b317d3c217` | Gemini 原生流共用 SSE framer，剥离注释、id/retry，将独立上游注释心跳转换为 SDK 可解析的 `data: {}`；统一 CRLF 帧边界，保留错误事件脱敏、终态和真实用量。 |
| #914 / `7fd4239307f1` | Responses/Chat 转 Anthropic 时按 Kimi/MiniMax 家族选择缺省输出上限。映射后的真实模型优先，opaque deployment ID 可回看请求模型；显式上限保留。 |
| #918 / `2189b1946235` 的兼容片段 | 补齐 Gemini metadata/终态后的心跳抑制，以及映射模型和合成上限保护。thinking headroom 只作用于新识别家族的合成默认值；Antigravity 保留 64,000 上限。 |

本地 Claude 缺省 thinking 预算提升和显式不足时的 400 错误继续保留，DeepSeek 原生推理历史策略不变。Gemini 心跳不参与 token 用量，也不会覆盖真实终态/部分 usage；收到 finishReason 或有效 blockReason 后停止合成心跳并过滤尾随空对象。

## 冲突决定与延期

- #836 的备份恢复片段已有本地 streaming fail-closed lexer；媒体 SSE 的 16 MiB 容量保留，不照搬更小上限。没有对应入口的 debug dump 和通用出站框架不引入。
- #862、#908 的不完整流/499 输出估算和洪流免单策略未采用，继续依据真实终态与已观察部分用量结算。#869 的自动请求重放和 #918 的全局 thinking clamp 也未采用。
- #892 的徽标缺陷发生在上游 `mergeKeyLocally` 增量更新路径；本地编辑后完整重载列表，没有该触发路径。#921 防 shell 注入针对新动态模型发现 UI；本地 Gemini CLI 使用固定模型，没有该输入入口。
- #850 会把 TPS 从整请求平均改为扣除 TTFT 的速率，保留本地指标口径。可选筛选、499 文案、autofill 和全站移动端/视觉改版本轮延期。
- 团队、分站、RBAC、新账本/预占、invoice、支付/crypto、Hosted 工具执行和整站改版继续排除。模型目录、自动价格/模型同步、账号人工停调度标记、路由缓存、异步 Redis/DB、PG 查询、合并结算、出站 gzip/DNS/LRU 等组延期，后续需分别核对本地生命周期、计费契约和集成证据；本轮不宣称已覆盖其中的安全或并发问题。

## 验证与保护

后端按包与测试名去重后，1,094 个顶层测试、2,716 项测试及子测试通过，0 失败、0 跳过。受影响包及定向回归覆盖配置/HTTP 连接、URL 校验、CSP、监控地址、Gemini 原生与兼容桥、映射模型缺省上限、thinking、真实用量、错误隐私、原生路由及来源检查点。最终去重统计和各命令结果保存在本地 `development/diagnostics/sub2api-selective-sync-20261206-v2435/final-acceptance.json`；protocol 单项为 297 个唯一测试及子测试通过。四类 Google SDK 解析规则使用本地复现验证，没有执行真实 SDK/厂商网络集成。

前端 92 项测试通过，覆盖 CustomPageView、语言键和 DOMPurify 的首页、公告、顶栏消费者。Vue/TypeScript、受影响文件 ESLint、Vite 生产构建、控制台资源检查和 pnpm 9.15.5 冻结锁安装通过。Edge 对生产 bundle 实际检查 390px 中文及 1920px 英文：恶意 Markdown 元素/属性被移除，图片、目录和真实剪贴板复制可用，独立 iframe embed 显示与按钮拖动可用；无页面异常、横向溢出或外部/真实厂商请求。四份截图已目视检查。

协议首轮新增测试的 8 项失败来自完整帧后的合法心跳计数和 request-ID 隐私夹具；修正新增测试后，两棵受影响测试树的 10 项全部通过，生产代码未随夹具修正变化。浏览器夹具也按既有“同源/显式可信来源可携 token”的规则修正，未改变产品权限。

427 份保护文件中，426 份保持原哈希；唯一预期例外为 `deploy/config.example.yaml` 的 45 秒默认值和说明。四份用户原有测试逐字节保留且不暂存。SQL、Go modules、实际部署配置、首页、价格/倍率和个人 VERSION 保持原状，HEAD 与暂存区不变。

Go 静态检查按仓库配置执行，结果为 0 issues；Linux amd64、CGO=0 的最终 embed 构建通过，仅用于本地验证。敏感扫描和 `git diff --check` 通过。未运行真实 PostgreSQL/Redis 集成、真实 SDK/厂商调用、Linux 原生运行、race 或持续 fuzz；这些检查不在本轮本地验收结果中。
