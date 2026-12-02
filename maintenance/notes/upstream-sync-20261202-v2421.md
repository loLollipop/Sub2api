# 二改 v2.4.21 选择性同步（2026-12-02）

## 固定来源和范围

- 个人基线：v2.1.77，`febcfc4ed637e34cc62c626aeee5282df60e6ba2`；分支 `sync/upstream-20261202-v2421`。
- 二改 `kiss-kedaya/sub2api`：正式 v2.4.11（`7ccf32091154c40f032a18261aa63b7c8b48d4aa`）至正式 v2.4.21（`9d06299b14275279d4ff7236b3dfe752a9770893`）。范围共 73 个提交、1110 个变化路径和 31 份新 SQL；仅适配下面五组、六个源提交。
- 原版 `Wei-Shaw/sub2api`：正式检查点保持 v0.2.26 / `9494105c7e350937a61bd78b3f913a5a10867f58`。未导入未发布 main。
- 二改 main 观察值 `a58e3d2eefccb39e8679d6d03435ef29e519b3a1` 仅供记录；采用边界固定在上述正式发布。

完整提交、路径和延期原因见 `fork-selection-ledger-20261202-v2421.json`。已采用部分核对实现、调用方与测试；延期模块没有声称逐行审计。检查点代表已审查的来源历史，不代表全量合并，也不改变个人发布版本。

## 采用和本地适配

| 修复组 | 来源提交 | 本地行为 |
| --- | --- | --- |
| Codex 外部上下文 #782 | `d4a387943fc94e8c7db72e3b2cee24aa90be7199` | 补充正式版已知上下文名称与合法 writing-block 分片；继续使用 RawMessage，拒绝重复字段，保留真实工具及未知输出的原有校验。 |
| SSE #773 / #775 | `fea9f052eb3c32fad5d3368502e05b18d6f89ae7` / `77d83f1d2bcc81a43f891e857619eb49a9fff911` | Anthropic 直通和原生 Messages 共用有界事件处理，识别粘连/多行/空错误事件；不完整 JSON 不建立终态或覆盖实测用量。raw Chat 增加字节活动检测、配置超时和 keepalive；Responses 异常退出关闭未完成事件。 |
| 脱敏字段路径与文档 #780 | `53dcd14e2611e5024db294b5f0ff76e50e5c9f04` | 已知 JSON 字段路径和公开 Claude 文档不再被当作主机误删；DNS/transport 主机、私网域名、凭据和原有 JSON/SSE 脱敏继续处理。 |
| 用户 CSV 游标导出 #804 | `a50fabda2217667b499ea39657be0569642b5d7c` | 首页固定 MAX(id)，后续按 created_at/model/id 与 ID 次序续取，避免新增记录引起 OFFSET 漂移；模型游标使用数据库实际排序表达式。保留鉴权过滤，不插入在途记录。普通列表分页与管理员导出保持原入口；混合版本回退到既有 OFFSET 漂移检查。 |
| Anthropic system-role #789 | `42d767623340e00b0f95b1d6441d97ff1e7bbbed` | 将可提升的文本 system 消息追加到已有顶层 system 之后，保留缓存元数据、非文本内容及正式 beta 控制消息；覆盖普通/透传/原生桥、token-count、Vertex、Bedrock 和 Antigravity 请求链。无适用消息时保留原字节。 |

SSE 改动沿用本地首包暂存、无输出切号、真实终态/部分用量、断连继续排空和财务错误处理。原生 Messages 在已写脱敏错误事件后返回 typed stream error，避免将流错误当作正常完成；错误原文仅进入原有内部诊断。未引入统一免计费标记或失败用量日志抑制。

## 明确延期与保留

- 团队/分站/新账本及其 schema、Models.dev 自动价格源、全站主题均未导入；31 份新 SQL 全部留在来源侧。
- #780 按组脱敏开关及迁移不导入；#775 大请求 retry cap、配置和整套 body/outcome 框架不导入；#809 失败请求 usage log 抑制不导入。
- 原版未发布 main 的未知上下文通用兜底不采用。性能扫描/缓存/保留期改动及其他模块继续按清单延期。
- 保留本地主题、Images API/批量生图/分组、原生路由、价格/倍率、真实用量计费和失败诊断。SQL、依赖、部署/生产配置、个人 VERSION 2.1.77 和四份用户原测试作为保护项核验。

## 验证

后端定向回归按包/测试名去重后，955 个顶层测试、2428 项测试及子测试通过；另有 191 项 fuzz seed 记录通过（未运行持续 fuzz）。包含 Codex/真实工具校验、游标参数与 SQL、SSE/原生路由/断连用量、财务与隐私、system-role 全调用链、检查点及用户原有测试。历史全范围回归的失败已由修复后的受影响范围复测全部消除；独立 WebSocket 等已通过证据复用，不重复累计轮次。

前端 3 个文件共 48 项导出回归、语言键检查、Vue/TypeScript、受影响文件 ESLint、Vite 生产构建和控制台资源检查通过。实际生产 bundle 在 Edge headless 中完成 4 个 CSV 下载场景（1440px/390px × 游标/旧节点回退），每份 CSV 的三行顺序和内容正确，无内部账号字段、页面异常或外部请求；API 由本地 fixture 提供，已查看桌面和移动端渲染。

受影响后端包沿用完整 golangci-lint 配置、仓库 CI 默认 build tags 和 tests=true 检查通过，未按变更行过滤；带 `//go:build unit` 的文件由上述 unit 回归编译和执行。额外启用 unit 标签的静态审计报告 97 项，其中本轮新增的两处 strings.Builder 返回值和一处测试 selector 已修；其余 94 项位于与基线逐字节相同的既有测试文件。本轮没有修改这些无关测试，没有将额外 unit-tag lint 描述为全绿，也没有在修复三处后重跑该额外审计。明细为 `backend-lint-unit.log` 和 `unit-lint-audit.json`。

无数量限制的默认标签检查另报告三处新增 Builder 返回值，已同样修正。最后这些静态修正仅显式忽略 Builder 不会失败的返回值及简化测试字段选择，没有重复运行此前已通过的行为回归。

Linux amd64 embed 构建通过，包含本轮生产前端，仅作为本地验证制品。四份用户原测试逐字节核验，SQL、依赖、部署文件、个人 VERSION、HEAD 和暂存内容保持不变；Go 格式、新文件空白和 git diff 检查通过。

修复前后证据保留于 `development/diagnostics/sub2api-selective-sync-20261202-v2421/`：原隐私实现复现十处合法文本误脱敏；Go overlay 在不回退工作树的情况下复现旧 SSE 实现的不完整事件/多行用量问题。首次回归还发现 staged EOF、首包前 keepalive 和错误帧伪用量覆盖，均已修复并通过历史及新增断言。

未运行真实 PostgreSQL/Redis 集成、真实厂商请求、Linux 原生运行、race 或持续 fuzz。SQL 执行测试使用 SQLite，不能替代 PostgreSQL 的实际执行计划/排序环境；既有 PostgreSQL request-ID 检查因未设置 `SUB2API_TEST_DATABASE_URL` 跳过一项。Windows 环境 CGO 为 0、没有可用的 C 编译器，未启用 race。

本轮仅修改本地工作树，未 commit、push、发版或部署。

## 后续发布授权

用户随后授权提交 GitHub 并更新部署，本轮选择性同步与已验收的首页响应式修复合并准备发布为个人 v2.1.78。同步时的 VERSION 2.1.77 与本地检查证据保留；最终 PR/CI、制品、备份恢复及生产验收记录于 `development/diagnostics/sub2api-release-v2178-20261202/`。
