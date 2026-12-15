---
status: active
last-verified: 2026-12-16
verified-by: 2026-12-16 `TASKS-SUSPEND-MERGE` 台账处置（只改文档）：`X6c-B`（`/version.channel` 由装配派生）标「并入 `X6c`（2026-12-16）」，`X6c` 补「必须包含 `/version.channel` 由装配派生，同批完成」；两条原文与重开条件保留。此前：2026-12-04 文档复核（TC-01 跨仓待核项收口：§10 pin 记录方向订正，实测 pin = v0.17.0；仅文档复核）；此前：2026-12-01 真钱重开条件收窄（主任裁决，ODR-077 + 本仓 ADR-0005）：`X6c` / `X6c-B` 的重开裁决条件 = 系统全面验证通过（ODR-077 D2 五项）+ 主任明确启动；开工前提 = 原 P1~P5 逐项取证；状态维持 ⏸；此前：2026-11-30 `X6c` / `X6c-B` 重开条件复核（不成立：P1~P5 无一满足——仓内 XTP SDK 头文件/库文件 0 个、零 `import "C"`、无测试账号与柜台端点）；此前：2026-11-13 `BROKER-LIVE-LOOPBACK-GUARD` 按主任裁决结案（A 维持 Warn + 成文；实现落点订正到 core `pkg/brokerhttp/trader.go`，本仓无等价代码 ⇒ 活跃层改指针、原文与订正移入归档；ODR-074 D5）；2026-11-13 `BROKER-CI-GATES` 施工收口（CI 起 `postgres:16` + 迁移步 + 覆盖率门 73，实测 total 78.0%；见 `completed-2026-11-13`）；此前：2026-11-13 五角审查立单（只立单不施工）——档 3（实现）新立 `BROKER-LIVE-LOOPBACK-GUARD` ⏸（待主任裁决 fail-closed / 维持 Warn）；档 4（测试）新立 `BROKER-CI-GATES` ⬜；此前：2026-11-12 `X-CI-RACE-STATICCHECK` 补 CI 的 `-race` 与 `staticcheck` 门（staticcheck 本地 EXIT=0；`-race` 因本机无 cgo 未跑，交由 CI ubuntu 覆盖，已登记）；2026-11-12 `X-DEP-BUMP-CONSUMERS` 回补 `govulncheck` CI 门（BROKER-DEP-BUMP 首轮只跑本地验收、未进门；本次补 CI 步，降 pgx 复红/还原复绿）；2026-11-12 全面审查 W7 三单收口（`BROKER-DEP-BUMP`：pgx v5.11.0 + x/text v0.44.0 + `go` directive 1.26.11，`govulncheck` EXIT=0，破坏验证降版复红/还原复绿，ackstore PG 集成腿因本机无 `BROKER_TEST_DSN` 未跑并登记重开条件；`BROKER-AUTH-ADR`：新增 ADR-0004 固化鉴权姿态与 kit JWT 分叉例外 + runbook §2.1 轮换 + api-schema 指回，未改代码；`BROKER-RETRY-AFTER`：429 `rate_limited` 补 `Retry-After`（值来自 `rateLimitedRetryAfter` 常量）+ 2 条用例 + 破坏验证，全量 build/vet/test 绿）；2026-11-11 全面审查 W7 台账立单（A5 授权）——新立 3 条六字段单，证据坐标引 ODR-072 / ODR-069（`tellurion-docs:docs/archive/odr/`）；此前 QT-45 / X6c 终态裁决（2026-11-10：主任授权执行侧裁定 ⇒ `QT-45` 收口 ✅（Mock 全绿 + fail-closed 骨架 + 装配闸为终态）、`X6c` 转 ⏸ 挂起（外部依赖 P1~P5，重开条件与流程见 ADR-0003）；B 组债务结论与 C 组验收清单保留）；QT-45 收口复核（2026-11-10：⑤ 三条判据逐条点名用例全绿，③ ① 「两实现」因 XTP 仍是 fail-closed 骨架未完成 ⇒ 🔶 → ⛔，唯一硬前置 = X6c P1~P5；同轮 core R4 退役已确认完成）；SVC-BROKER-G3 前置复核（2026-11-10：QT-51 已合入 `a2e388a`、`main:pkg/backtest/execution/port.go` EXIT=0，叠加 G1 HTTP 面已落 ⇒ 两道前置全部解除，状态 ⛔ → ⬜；施工四步逐条列明，未做一步不勾；X6c 仍 ⛔）；G4 ✅（失败语义六类 / 就绪口径 / runbook / 内存演练 + 真 PG 停库→恢复演练与幂等映射核对，2026-11-07 晚补齐）+ G1 ✅（订单/查询/对账 HTTP 面 + 12 码映射 + 键集用例 + 真实二进制 smoke）+ G2 ✅（PG 集成腿真跑 9 条全 PASS）+ R10 施工；此前 G7（施工 ⑤）X6c ⛔ 判定、R2 裁决、R5 申报数量纯函数
completed-2026-12-01: `BROKER-V17-LIMIT-PRICE-AVGFILL-TRISTATE` ✅ —— pin 升 `tellurion-contracts v0.17.0`（AD-1/AD-2）：`LimitPrice` / `AvgFillPrice` 指针三态全链路打通，400 拆成可区分的 `limit_price_required` / `limit_price_not_allowed`（12 码 → 14 码），`Fingerprint` 编码不变（缺价仍归一成 0）；5 条破坏验证逐条复红。提交见 `git log --grep LIMIT-PRICE-AVGFILL`，原文与施工记录在 `docs/archive/tasks-archive-2026-12.md`
completed-2026-12-01: v2.0 W3 `I-V17.P4`（broker 腿）✅ —— `internal/reconcile` 补「差异未分类」机械判据 + 「差异未处置禁止发布 TCA」发布闸（`GateForTCA`）；提交见 `git log --grep "I-V17-P4"`，证据 `reports/v2/COVERAGE.d/E-V17-3-broker-reconcile.md`；同批立跨仓阻塞 `BROKER-V17-ARRIVAL-PRICE-PASSTHROUGH` ⛔
completed-2026-12-01: `BROKER-V17-ARRIVAL-PRICE-PASSTHROUGH` ✅ —— 该能力引入于 `tellurion-contracts v0.12.0`（当日 pin 由 `v0.11.0` 升至 `v0.12.0`；随后已升至 `v0.17.0`），`Mock` 只透传到达价（捕获才写键 / 未捕获不写键 / 显式 0 报 `invalid_order`），指纹不含该字段；5 条破坏验证逐条复红。提交见 `git log --grep BROKER-V17-ARRIVAL-PRICE-PASSTHROUGH`，原文与施工记录在 `docs/archive/tasks-archive-2026-12.md`
completed-2026-11-13: `BROKER-CI-GATES` ✅（提交见 `git log --grep BROKER-CI-GATES`；实测库侧 9 条 SKIP→PASS、覆盖率 78.0% → 门 73%），原文与施工记录在 `docs/archive/tasks-archive-2026-11.md`
completed-2026-12-01: v2.0 `I-V36.P5`（**broker 腿**）✅ —— 「无 ACK 不得视为成交」门禁：`MockOptions.NoAck` 注入回执丢失（超时/丢包/发送后断连），`PlaceOrder` 回 `nil + unknown_state`（不回 `accepted`/`filled`），重放与重复查单都不推进成成交；证据 `reports/v2/COVERAGE.d/E-V36-2-broker-ack.md`，原文与施工记录在 `docs/archive/tasks-archive-2026-12.md`。**`E-V36-2` 整体仍未通过**：ACK 语义主体 = core `pkg/ledger/ack.go`，不给本仓发牌（见 §二）
completed-2026-12-04: 跨仓待核项 `TC-01`（pin 记录方向相反，被读成 v0.17.0 → v0.12.0 降级）✅ —— 仅文档订正：`docs/ARCHITECTURE.md` §10 两条 `tellurion-contracts` pin 记录改为「该能力引入于 v0.12.0（当日 pin 由 v0.11.0 升至 v0.12.0）→ 当前 pin v0.17.0」单调不减，与 `go.mod` / `go.sum` 实测一致（`8de724e` = v0.12.0 → `fe0375e` = v0.17.0）；验收 `go list -m github.com/ruoxizhnya/tellurion-contracts` = v0.17.0、`git grep -n 'pin 升.*v0\.12\.0' -- docs/ARCHITECTURE.md` 零命中；未改代码，可据此在 docs 仓销 TC-01
completed-2026-12-15: `CORE-V2-GATES-UNWIRED`（broker 腿）✅ —— `reconcile.GateForTCA`（`I-V17.P4` 出口闸）从「无生产调用方」接进真实请求路径：新增 `POST /api/broker/reconcile`（`internal/httpapi.handleReconcile`）——两侧快照先 `Reconcile` 再出口闸，或直接交外部 `discrepancies`；未分类 → `400 discrepancy_unclassified`，未处置 critical/warning → `200` 但 `decision.publishable=false`。判据 `TestReconcileEndpoint_*`；破坏验证：摘掉 `GateForTCA` 调用 ⇒「critical 拦发布」用例变红。文档同步 `api-schema.md` §1.5.1 + `dataflow.md` §2 第 13 条。提交见 `git log --grep CORE-V2-GATES-UNWIRED`
---

# TASKS — tellurion-broker 未完成项

> **归档说明（2026-11-11）**：本文件已瘦身为「只装未做的事」。2026-11-10 及以前已收口（✅）的任务原文、施工记录、验收输出与破坏验证，已逐字移入 [`docs/archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md)；该文件顶部有「检索索引」表（ID / 标题 / 收口日期 / commit / 证据链接）。检索：`grep -n "<任务ID或commit>" docs/archive/tasks-archive-2026-11.md`。
>
> 状态：`⬜ 待做` / `🔶 进行中` / `⛔ 阻塞（有未解除前置）` / `⏸ 挂起（外部依赖或已裁决暂不实施；**不计入开放项**，重开须另立单并满足该条「重开条件」）` / `✅ 完成（附日期，随即移入归档）`

## 一、未做 / 挂起 / 外部依赖

> 本节 = 本轮（2026-11-11）台账重整后剩下的挂起项（`X6c` 及其派生项）+ 全面审查 W7 新立 3 单（`BROKER-DEP-BUMP` / `BROKER-AUTH-ADR` / `BROKER-RETRY-AFTER`）。此前已收口单的正文与施工记录全部在归档文件里。
>
> **2026-11-12 进展**：全面审查 W7 三单**全部收口** ✅ —— `BROKER-DEP-BUMP`（pgx v5.11.0 + x/text v0.44.0 + `go` directive 1.26.11，`govulncheck` EXIT=0；ackstore PG 集成腿当日补跑 **12/12 PASS、0 SKIP**，临时库验毕即删；工具链升级已由主任确认保留并登记在 `AGENTS.md` §2 与 `runbook.md` §11）、`BROKER-AUTH-ADR`（新增 ADR-0004 + runbook §2.1 轮换 + api-schema 指回，未改代码行为）、`BROKER-RETRY-AFTER`（429 `rate_limited` 补 `Retry-After` + 两条用例 + 破坏验证）。原文与落账见 [`archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md#BROKER-DEP-BUMP)。本节回到「只剩 `X6c` 派生项」。

### BROKER-V17-LIMIT-PRICE-AVGFILL-TRISTATE · `limit_price` / `avg_fill_price` 指针三态 [P1] ✅ 2026-12-01

> 已收口：contracts `v0.17.0`（AD-1/AD-2）已把两个字段改成 `*float64` 并新增 `Validate`，本仓升 pin 后完成构造 / 回带 / 校验，400 拆成 `limit_price_required` 与 `limit_price_not_allowed` 两个可区分码；原文、wire 向量逐条判定与破坏验证输出在 [`docs/archive/tasks-archive-2026-12.md`](archive/tasks-archive-2026-12.md#BROKER-V17-LIMIT-PRICE-AVGFILL-TRISTATE--limit_price--avg_fill_price-指针三态-p1--2026-12-01)。

### BROKER-V17-ARRIVAL-PRICE-PASSTHROUGH · 执行账本 `arrival_price` 回传 [P1] ✅ 2026-12-01

> 已收口：contracts `v0.12.0` 引入可选字段并发布，本仓升 pin 后完成透传（当日 pin 由 `v0.11.0` 升至 `v0.12.0`，随后已升至 `v0.17.0`）；原文、施工记录与破坏验证输出在 [`docs/archive/tasks-archive-2026-12.md`](archive/tasks-archive-2026-12.md#BROKER-V17-ARRIVAL-PRICE-PASSTHROUGH)。

### X6c · 真钱通道（XTP 全量适配器）[P1] ⏸（外部依赖）

- **① 目标**：把 `XTPTrader` 从 fail-closed 骨架做成可上真钱的适配器。
- **② 上下文**：`docs/adr/0003-真钱通道暂不实施与重开条件.md`（2026-11-10 裁决）定本阶段终态 = Mock 全链路全绿 + `XTPTrader` fail-closed 骨架（零 fake success）+ 装配闸；阻塞条件见 `docs/x6c-xtp-readiness.md` §4 的 P1~P5（SDK / C 工具链 / 柜台网络 / 测试账号 / 可盯盘时间窗）。
- **③ 要求**：重开时按 `ADR-0005` + `ADR-0003` 写死的流程：① 先过 `ODR-077` 的裁决条件（系统全面验证 + 主任明确启动）；② P1~P5 逐项取证（开工前提）；③ 立 X6c 施工单（下单/撤单/查单/回报/心跳/重连/限流 + 柜台错误码映射 + 真实 `QuerySettlement`）；④ 立真钱形态 ADR；⑤ ADR-0003 标 `Superseded by 000N`。
- **④ 约束与非目标**：重开前禁止任何「已支持实盘」表述；B 组债务（保留期 90 天占位、R8 密钥形状、R9 暂不收紧）与 C 组接入验收清单**原样作为准入清单**，不得丢失。
- **⑤ 验收**：`ADR-0005` 的裁决条件（系统全面验证 + 主任明确启动）与 P1~P5 取证完成，`ADR-0003` 的重开流程四步全部走完。
- **⑥ 边界**：本仓通道实现；真钱形态的进程拓扑另立 ADR。
- **重开条件（2026-12-01 收窄，`ODR-077` + 本仓 `ADR-0005`）**：**裁决条件**两条同时成立 ——
  ① **系统全面验证通过**（ODR-077 D2 五项：v2 P0a 全闸无人干预 100 次 / P1a 四项 / P1d 冻结 V1 / 全闸形态验收 / 无开放 P0·P1 缺陷）；
  ② **主任明确启动**（书面指令，口头不算）。
  **开工物理前提**另按原 `ADR-0003`：`docs/x6c-xtp-readiness.md` §4 的 P1~P5 逐项取证（不因本裁决放宽，也不会因到手自动解冻）。Mock 全绿不构成任何一条。
- **最近复核（2026-11-30）：不成立，P1~P5 无一满足**。可机械复查的证据：① **P1 SDK**：仓内 `*.h` / `*.so` / `*.dll` / `*.lib` / `*.a` 文件数为 **0**，注释里承诺的 `internal/cgo/xtp/` 目录不存在；② **P2 测试账号**：无任何账号/柜台连接信息落点；③ **P3 柜台网络**：无可达柜台端点；④ **P4 C 工具链**：仓内 Go 代码零 `import "C"`（`rg` 仅命中文档），无 CGO 构建需求；⑤ **P5 可盯盘时间窗**：无。P1 就断，其余四项无从谈起 ⇒ 维持 ⏸，`X6c-B` 同批继续挂起（属 X6c 准入项）。
- **2026-12-01 追加**：重开条件已由 [`ODR-077`](https://github.com/ruoxizhnya/tellurion-docs/blob/main/docs/archive/odr/odr-077-real-money-gate-system-verification.md) 与 [`ADR-0005`](adr/0005-真钱通道重开条件-系统全面验证与主任启动.md) 收窄（系统全面验证通过 + 主任明确启动 + 原 P1~P5）；状态不变，仍不计入开放项。

> **合并登记（2026-12-16，主任决定）**：原独立派生单 `X6c-B` 已并入本单（同日）；重开时**必须包含 `/version.channel` 由实际装配的通道派生**（不得写死常量），该项必须与 X6c 同批完成，不可单独跳过。

### X6c-B · `/version` 的 `channel` 改为由实际装配的通道派生 [P1] ⏸

> **合并记录（2026-12-16，主任决定）**：本单**并入 `X6c`**（2026-12-16）——`/version.channel` 由实际装配的通道派生是 X6c 真钱通道的准入项，随 X6c 同批完成，不再单列；下方六字段与重开条件原样保留。

- **① 目标**：`/version.channel` 反映**真正装配**的通道，不再是手写常量。
- **② 上下文**：`cmd/brokergateway/main.go` 的 `/version` 当前返回写死的 `"channel": "mock"`（注释也写死「供 core 启动期核对」）。一旦存在多于一种通道实现或引入配置切换，这个常量就会骗过 core 的启动期核对（core 侧按 `channel` 决定是否接受，见 `tellurion:pkg/brokerhttp/trader.go`）。
- **③ 要求**：① `channel` 从装配点（实际构造的 `BrokerGateway` 实现）取值，保留单一真相；② 未知通道不得回落到 `mock`；③ 补一条「装配 X ⇒ `/version` 报 X」的用例。
- **④ 约束与非目标**：不改 `/version` 的其余字段与 core 的核对契约；不新增通道实现。
- **⑤ 验收**：换装配实现后 `/version.channel` 随之变化；破坏验证 = 改回常量 ⇒ 用例红。
- **⑥ 边界**：本仓 server 装配；core 侧消费归 `tellurion`（`CORE-BROKER-RUNTIME-RECHECK`）。
- **重开条件**：随 `X6c`，即 `ODR-077` + `ADR-0005` 的裁决条件（系统全面验证通过 + 主任明确启动）成立，且 P1~P5 取证完成；`X6c` 重开时**必须同批完成**（属 X6c 的准入项，不可单独跳过）。

### BROKER-CI-GATES · CI 起 PG 并设覆盖率门（1 条 DB 用例不再 skip）[P2] ✅ 2026-11-13

> 已收口：原文与施工记录在归档「2026-11-13 收口」节；实测库侧 9 条 SKIP→PASS（旧口径「1 条」）、覆盖率 78.0% → 门 73%。

#### 2026-11-30 v2.0 门禁：本仓不新立单（附理由）

> 目标 §4 明写 `broker` **无 v2.0 目标增量**，继续维持 Mock 边界。v2 目标 §8 再次明确：完整订单生命周期、重连、回报去重与对账、灾备**不进入 P0~P2 前置**，也不得借 v2.0 提前复活；真钱重开仍按 ADR-0003 的 P1~P5 与 `X6c` 流程。
> 因此本仓在本轮 v2 门禁里**没有可开工单**；`X6c` / `X6c-B` 的重开条件不变。
>
> **2026-12-01 订正**：上一句「重开条件不变」只对 2026-11-30 当日有效；真钱重开条件已按 `ODR-077` + `ADR-0005` 收窄为「系统全面验证通过 + 主任明确启动 + 原 P1~P5」。本仓仍无可开工单。
>
> **2026-12-01 v2.0 W3 派单订正（推翻本小节 2026-11-30 的「无 v2 增量」口径）**：`tellurion-docs:docs/design/v2-0-implementation-design.md` §1 表与 §3 矩阵对本仓只分配两项 —— `I-V17.P4`（对账，复用 `internal/reconcile`，E-V17-3）与 `I-V17.P1` 的「broker 只回传 `arrival_price`」；§2.2 W3 串行表无其他 broker 条目。前者已收口（见 frontmatter `completed-2026-12-01`）；后者原因 contracts 缺字段立 `BROKER-V17-ARRIVAL-PRICE-PASSTHROUGH` ⛔，**2026-12-01 随 contracts `v0.12.0` 发版 + 本仓升 pin 施工完成 ✅**。**执行账本持久化不在本仓**：ADR-048 D4/D5 已裁定唯一权威归 core `pkg/ledger`，本仓不建表、不立 ADR（见 `db-schema.md` §1/§4/§5）。
>
> **2026-12-01 追加派单（主任）**：`I-V36.P5` 的 **broker 腿** —— 通道边界「无 ACK 不得视为成交」门禁（`E-V36-2`）。分配面由上句的两项变三项；门禁已落 `internal/gateway/ack_gate_test.go`（frontmatter `completed-2026-12-01`），证据 `reports/v2/COVERAGE.d/E-V36-2-broker-ack.md`。**`I-V36.P5` 主体（ACK = 订单/持仓落账确认）仍不在本仓**，挂起与重开条件见 §二指针表。

## 二、跨仓指针（不在本仓，勿双写）

| 事项 | 去哪 |
|---|---|
| core 侧通道核对与运行期复校验 | `tellurion:docs/TASKS.md` → `CORE-BROKER-RUNTIME-RECHECK` / `CORE-BROKER-STARTUP-PRECONDITION` |
| 报文契约形状 | `tellurion-contracts:docs/TASKS.md` |
| `live` + 回环地址的告警级别（`BROKER-LIVE-LOOPBACK-GUARD`，2026-11-13 裁决 A：维持 Warn + 成文） | **实现不在本仓**：`tellurion:pkg/brokerhttp/trader.go:78-99`（`resolveChannel` live 分支 + `isLoopbackHost`）。本仓无等价代码，仅有 `cmd/brokergateway/main.go:98-101` 关于 `/version.channel` 的注释；成文与 core 台账归 `tellurion`。原文、位置订正与裁决见 [`archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md#BROKER-LIVE-LOOPBACK-GUARD) |
| `I-V36.P5` **主体**：ACK = 订单/持仓落账确认（`E-V36-2` 的账本侧判据 `TestAckChain`） | **不在本仓**：`tellurion:pkg/ledger/ack.go`（`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 V-36；明写**不复用** `broker.order_acks`）。本仓只做**通道边界**：「无 ACK 不得视为成交」已落 `internal/gateway/ack_gate_test.go`（`I-V36.P5` broker 腿）。**重开条件**：core 立 `I-V36.P5` 施工单并落 `pkg/ledger/ack.go`（ACK 形状若需跨仓共享，先由 contracts 发版、本仓再升 pin 消费——本仓不做 ACK 落账、不建表） |

## 维护本文件

- **新增单**：写全六字段；六字段里必须显式引用**冻结契约的路径与节号**（契约仓的包路径、设计文档的节号），不许写"参考相关实现"。
- **派工前先证伪前提**：读码核对工单写的前提；不符就停下回报 + 给拆法，不硬做、不扩范围。
- **跨仓引用写 `repo:path`**（如 `tellurion:docs/TASKS.md`），不做可点击相对链接。
- **顺序纪律**：同一波次内撞同一批文件的单按单号串行，一单一 commit。
