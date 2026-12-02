# 双源 v2.4.23 / v0.2.27 选择性同步（2026-12-02）

本轮用户先授权本地同步，并委托处理兼容冲突。同步阶段个人版本保持 2.1.78，未提交、推送、发布或部署；随后授权 GitHub 提交及更新部署，见文末发布授权记录。

## 正式来源

- 二改 `kiss-kedaya/sub2api`：v2.4.21 / `9d06299b14275279d4ff7236b3dfe752a9770893` 至 v2.4.23 / `6a6e5b47cac88509ceb12b0faaa96820f713d61c`。18 个提交、406 个变化路径、1 份新 SQL。正式 v2.4.22 于北京时间 12 月 2 日 17:30:28 发布，v2.4.23 于 20:00:42 发布。
- 原版 `Wei-Shaw/sub2api`：v0.2.26 / `9494105c7e350937a61bd78b3f913a5a10867f58` 至 v0.2.27 / `4f41f253f4422753ce7ba16f7ad7ab5d0bdf05e5`。86 个提交（46 非合并）、179 个变化路径，无新增 SQL；正式版于北京时间 12 月 2 日 16:35:24 发布。
- 来源取自本地完整 Git 对象。检查点仅代表选择性审阅/适配，未发布 main 不导入。完整提交/路径清单分别见[二改清单](fork-selection-ledger-20261202-v2423.json)和[原版清单](original-selection-ledger-20261202-v0227.json)；延期项未宣称逐行审计或完整采用。

## 采用与本地适配

| 来源提交 | 结果与适配边界 |
| --- | --- |
| 原版 `a622eca4f`、`1a55e8297`，二改 #814 隐私片段 | 在既有 `clientprivacy` 错误出口层删除完整 `misalignment` 字段，覆盖 HTTP JSON、命名/多行 SSE、WS ingress、HTTP bridge 和文本/二进制 passthrough。JSON token 遍历处理重复键和转义键；成功模型/工具内容保持原样，分类、原始诊断、用量和财务保护仍使用原始响应。 |
| 原版 `e40a84eda` | 旧式 enabled thinking 的缺省 `max_tokens` 不足时补至预算 +1000。用户显式上限不足时返回可识别的转换错误及明确 400，不扩大显式上限、不发起上游请求。原有低档、无 thinking、adaptive 模型及 DeepSeek 原生推理策略保留。原生 Responses/Chat 调用方只对这个固定格式错误公开说明，其余转换错误继续沿用既有信息边界。 |
| 原版 `b089e6089` | 工具 schema 只发送 Vertex 支持的字段/format；oneOf 在没有 anyOf 时转换为 anyOf，其余被移除的新约束按键名排序写入 description。保留工具数量、同名 properties、既有 const/enum 和整数边界转换及确定性序列化，不引入 schema 探测服务。 |
| 原版 `5620cd6ba` | 移除生成的 Codex HTTP/WS、路由组和 Grok 模板中的退役配置；网络配置改为 `[sandbox_workspace_write] network_access = true`。保留本地认证模式、模型目录、本地文件模式和各平台原生路径。 |
| 原版 `0e35d49c9`、`7e563855f`，二改 #819 WS 片段 | 仅把发往 Codex 原生 WS 的字符串 input 副本转换为消息数组，与 HTTP OAuth 转换一致；空白转空数组。保存的客户端载荷、跨轮前缀和 HTTP bridge 路径保持原语义。 |
| 原版 `ef3649aaf` | Key 列表刷新时清空旧统计，等待时显示占位，获取失败/缺失时显示不可用。用户用量摘要每次查询清空旧值，失败时显示不可用；保留本地摘要/端点分开加载和更强的 generation/AbortController 旧请求隔离，补上错误列表失败后清除旧行。 |
| 原版 `2c09c5cc2` | 管理 Excel/CSV 增加图片输入、输出费用列，六种细分费用保留原始数值精度并以数值零补缺。保留分页收集、compact 关联、CSV 公式转义、倍率和计费汇总语义。 |
| 二改 `a155cf722` / #824 | 所有 strict Claude 模型均保留 assistant 中有非空字符串 data 的 redacted_thinking；非法 data/角色仍过滤。签名验证、重试剥离、空消息占位和原生国产模型规则保留；不导入 body probe 性能框架。 |

## system-role 冲突决定

采用二改 `b3f134b9e` / #825 的协议校验边界，删除上一轮加入的全局提升 helper 及八处调用。原生 Anthropic、API Key passthrough、两条 count_tokens、Bedrock、Vertex、原生国产 Anthropic 和 Antigravity 上游透传入口都保留 `messages[].role=system` 的原始位置，由实际提供方校验；不会将本应 400 的原生请求提升成可执行的顶层系统提示。已有顶层 system、缓存控制及 beta 授权字段继续由各入口处理。

OpenAI Chat/Responses → Anthropic 等明确的跨协议入口沿用既有 system/developer 转换；不恢复全局改写。在 Antigravity → Gemini 转换中同步原版 `8a1ca956f`（二改 #816 对应片段）：首个 model turn 前的系统上下文归入 systemInstruction，中途通知保留原位；紧随 model 的通知放到下一 user turn 的工具结果之后，不插断 functionCall/functionResponse。字符串/文本块通知统一空白处理，避免工具循环每轮改写提示前缀。

这个决定会让依赖上一版“自动纠正非法原生消息”的客户端重新收到提供方 400；正确的 Anthropic 客户端应发送顶层 system，OpenAI 客户端继续走已有兼容入口。

## 延期、排除与保护项

- 保留本地 Gemini 价格/倍率，不采用原版 `e141954af` 的 Argon/Carbon 基价翻倍；这里记录的是源代码变化，未宣称已核实厂商商业价格。
- 不采用 `cbde784ed` 的 pre-output 连接重置自动重试，避免改变上游重复计费风险；`e7f32da0a` 的 Retry-After 跨配置/handler/可用性契约另行评估。
- 二改 `95ebd17a2` 的 Gemini 原生工具/多轮/搜索桥延期；工具和 hosted search 计费需要独立适配。
- 二改 `f6b442f82` 的 Redis/Lua/pipeline、模型目录缓存、异步 session 写入及槽位释放延期，需要独立并发和性能验证。其余组合 pack 中的调度/告警/传输变更不随所选片段整包导入。
- 个人 uak_ 写权限、SQL399、分站/白标、USDT/支付、新账本、Bark 提醒链及整站 UI 继续排除。当前本地正常扣费通知已使用用户阈值，不将源版通知修复误称为本地同一故障。
- Codex 已知上下文白名单和 `x/image v0.45.0` 本地已有，不重复改动；原版未发布 main 的简单模式 group isolation 不导入。
- 四份用户测试、全部 SQL、依赖/锁文件、部署配置、个人 VERSION 2.1.78 和首页响应式组件按本轮基线保护。前端页面沿用本地主题、导出和路由；不引入分站 HomeView 变更。

## 验证

后端按包和测试名去重，1509 个顶层测试、3400 项测试及子测试通过；另有 191 项 fuzz seed 通过（未运行持续 fuzz）。覆盖 apicompat、Antigravity、clientprivacy、WS relay 全包，以及网关的隐私、原生/兼容协议、WS ingress/bridge、SSE、真实终态/部分用量、财务保护、thinking、schema、system-role 和来源检查点定向回归。原始错误详情仅从客户端出口移除，重复 usage 键仍由原始响应确定计费值；真实本地 WS 验证没有新增重放。

新增测试最初对已有错误契约的两处预期不准确（失败流仍应返回 error、Responses 错误码位于 error.code），已修正并定向复测通过；其余同输入的通过结果复用，不重复累计轮次。首次网关检查与补齐错误类型调用方的编辑重叠，编译读取了不同版本的依赖；固定源码后的回归已消除该编译问题。原始日志保留，最终有效结果见 `backend-aggregate.json` 和 `backend-regression-correction.json`。

前端四个受影响测试文件共 159 项通过，另有三项中英文语言键完整性检查通过；补齐了新增不可用提示的两个语言键。Vue/TypeScript、受影响文件 ESLint、Vite 生产构建与控制台资源检查通过。四个测试文件均已在既有 `make test-frontend` 的关键 CI 清单中，无需更改流水线。

实际生产 bundle 在 Edge headless 中完成手机 390px/中文和桌面 1920px/英文的六组场景：Key 刷新占位/统计失败、HTTP/WS 配置切换及剪贴板内容、用量摘要失败，以及真实 Excel 下载。配置经 TOML 解析且复制内容一致；下载文件的图片费用单元格经 XLSX XML 核对为数值类型。已查看手机与桌面实际渲染，无页面异常、外部请求或真实厂商调用。剪贴板校验等待异步写入完成，避免把上一份内容或 Windows 换行转换误判为新结果。

后端受影响包按完整 `.golangci.yml`、默认 build tags、`tests=true` 检查通过，0 issues；unit 标签文件由上述测试编译、执行和 vet。Linux amd64、CGO=0 的 embed 构建通过，含本轮前端，仅为本地验证制品。未运行真实 PostgreSQL/Redis 集成、真实厂商调用、Linux 原生运行、race 或持续 fuzz。

同步验收时 374 份基线保护文件哈希一致，其中四份用户原有测试逐字节保留；HEAD 和暂存内容不变，SQL、依赖、部署文件、首页响应式组件及个人 VERSION 保持原状。格式与 diff 空白检查通过。同步证据位于 `development/diagnostics/sub2api-selective-sync-20261202-v2423/`，本地分支为 `sync/upstream-20261202-v2423`。

## 后续发布授权

用户随后明确要求提交 GitHub 并更新部署，个人发布版本准备推进至 v2.1.79。发布阶段按哈希复用本地同步的行为测试、静态检查和浏览器证据；四份原有本地测试保留恢复副本并排除提交。精确 PR/main CI、自有 Release/GHCR、归档/buildinfo/module graph 校验、生产备份实际隔离恢复和既有 systemd 受控切换分别留存证据。无依赖、SQL 或生产配置变更，保留 v2.1.78 回滚程序。最终发布及生产验收记录位于 `development/diagnostics/sub2api-release-v2179-20261202/`。
