// 对账差异的「分类完整性 + TCA 发布闸」（I-V17.P4，ADR-048 D4）。
//
// 为什么闸在本仓：差异的**分类与严重度判定**归本仓（[docs/dataflow.md](../../docs/dataflow.md)
// §3 第 12 条），报告与留痕归 risk、TCA 报告与账本归 core/analytics。但「差异未处理
// 禁止发布 TCA」这条失败条件必须有一个机械判据，否则它只是文档里的一句话。
//
// `GateForTCA` 对一批差异做两件事：
//
//  1. **分类校验**：`kind` / `severity` 不在词表内 → `ErrDiscrepancyUnclassified`
//     （差异未分类，拒绝发布）。这条防的是外部输入：`Reconcile` 自己的输出一定带
//     分类，但 core 账本侧回传、旧版本差异、手搓报告都可能缺，不能让 TCA 悄悄跑过去。
//  2. **放行判定**：存在未处置的 blocking 差异（critical，或严格口径下的 warning）→
//     `Publishable=false`。info（as_of 漂移这类「不构成差异」的提示）不拦。
//
// 纯函数：零 I/O、零时钟、可并发；输入顺序即输出顺序。
package reconcile

import (
	"errors"
	"fmt"
)

// ErrDiscrepancyUnclassified 表示差异缺少可判定的分类（kind / severity 不在词表内）。
var ErrDiscrepancyUnclassified = errors.New("reconcile: 差异未分类")

// 词表。`Reconcile` 只会产出这些值；闸口对**外部输入**做同样校验。
var (
	knownKinds      = []Kind{KindCash, KindMissingLocal, KindMissingBroker, KindQuantity, KindMarketValue, KindFee, KindAsOfDrift}
	knownSeverities = []Severity{SeverityCritical, SeverityWarning, SeverityInfo}
)

// Valid 报告差异类别是否在词表内。
func (k Kind) Valid() bool {
	for _, known := range knownKinds {
		if k == known {
			return true
		}
	}
	return false
}

// Valid 报告差异等级是否在词表内。
func (s Severity) Valid() bool {
	for _, known := range knownSeverities {
		if s == known {
			return true
		}
	}
	return false
}

// GatePolicy 是发布闸的处置策略。
//
// **零值 = 严格口径**：critical 与 warning 都拦，只有 info 放行。没有默认构造函数，
// 是因为「默认宽松」会让这道闸形同虚设；`AllowWarnings` 必须在有消项记录时才显式打开。
type GatePolicy struct {
	// AllowWarnings 为 true 时 warning 不拦发布。
	AllowWarnings bool
}

// KindCount 是某一类差异的计数（按词表顺序输出，报告逐行可对）。
type KindCount struct {
	Kind  Kind `json:"kind"`
	Count int  `json:"count"`
}

// GateDecision 是一批差异的发布结论。
type GateDecision struct {
	// Publishable 为 false 表示差异未处置完，禁止发布 TCA（ADR-048 D4 的账本→报告链）。
	Publishable bool `json:"publishable"`
	// Counts 按词表顺序给出各类差异的条数（未出现的类别不列）。
	Counts []KindCount `json:"counts"`
	// Blocking 是拦下发布的差异（保持输入顺序）。
	Blocking []Discrepancy `json:"blocking"`
}

// GateForTCA 校验差异分类并给出 TCA 发布结论。
//
// ✅ 已接线（CORE-V2-GATES-UNWIRED，2026-12-15）：生产调用点是
// `internal/httpapi.handleReconcile`（`POST /api/broker/reconcile`）——给两侧快照
// 先跑 `Reconcile` 再交本闸，或直接把账本侧回传/旧版本的外部差异交本闸。
// 判据见 `internal/httpapi/reconcile_test.go`；「差异未分类整批拒绝」的用例仍在
// `internal/reconcile/gate_test.go`。消费方（core 账本 / analytics 报告链）按
// `Publishable` 阻断，不在本仓（闸只出结论，不写表、不告警）。
//
// 校验失败返回 `ErrDiscrepancyUnclassified`（包装具体位置），此时也返回零值
// `GateDecision` —— 分类不全时**不允许**调用方拿 `Publishable` 兜底。
func GateForTCA(diffs []Discrepancy, policy GatePolicy) (GateDecision, error) {
	decision := GateDecision{Counts: make([]KindCount, 0, len(knownKinds)), Blocking: make([]Discrepancy, 0, 2)}
	counts := make(map[Kind]int, len(knownKinds))

	for i, d := range diffs {
		if !d.Kind.Valid() {
			return GateDecision{}, fmt.Errorf("%w: 第 %d 条差异的 kind=%q 不在词表内", ErrDiscrepancyUnclassified, i, d.Kind)
		}
		if !d.Severity.Valid() {
			return GateDecision{}, fmt.Errorf("%w: 第 %d 条差异（%s）的 severity=%q 不在词表内",
				ErrDiscrepancyUnclassified, i, d.Kind, d.Severity)
		}
		counts[d.Kind]++
		if d.Severity == SeverityCritical || (d.Severity == SeverityWarning && !policy.AllowWarnings) {
			decision.Blocking = append(decision.Blocking, d)
		}
	}

	for _, kind := range knownKinds {
		if n := counts[kind]; n > 0 {
			decision.Counts = append(decision.Counts, KindCount{Kind: kind, Count: n})
		}
	}
	decision.Publishable = len(decision.Blocking) == 0
	return decision, nil
}
