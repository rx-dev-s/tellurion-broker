package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"tellurion-broker/internal/gateway"
	"tellurion-broker/internal/reconcile"
)

// 本文件是 I-V17.P4 出口闸（`reconcile.GateForTCA`）接进 HTTP 生产调用点的判据：
// `POST /api/broker/reconcile` 让纯函数闸在真实请求路径上可达。
//
// 破坏验证（独立 worktree）：把 handleReconcile 里的 GateForTCA 调用摘掉、恒返回
// `Publishable=true` ⇒ 「critical 拦发布」用例变红。

var recAt = time.Date(2026, 10, 23, 16, 0, 0, 0, time.UTC)

func recSnap(account string, positions ...gateway.Position) gateway.AccountSnapshot {
	return gateway.AccountSnapshot{
		AccountID:   account,
		AsOf:        recAt,
		Cash:        gateway.Cash{Total: 100000, Available: 90000},
		TotalAssets: 150000,
		Positions:   positions,
		Fees:        gateway.Fees{Commission: 50, StampTax: 30, TransferFee: 2},
	}
}

func recPos(symbol string, qty int, mv float64) gateway.Position {
	return gateway.Position{AccountID: "A1", Symbol: symbol, Quantity: qty, MarketValue: mv}
}

type recBody struct {
	Discrepancies []reconcile.Discrepancy `json:"discrepancies"`
	Decision      reconcile.GateDecision  `json:"decision"`
}

func postReconcile(t *testing.T, payload any) (int, recBody) {
	t.Helper()
	srv, _ := newTestServer(t)
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	status, body := doJSON(t, srv, http.MethodPost, "/api/broker/reconcile", string(raw), "")
	var out recBody
	if status == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("decode response: %v (%s)", err, body)
		}
	}
	return status, out
}

func TestReconcileEndpoint_CleanSnapshotsPublishable(t *testing.T) {
	status, out := postReconcile(t, map[string]any{
		"local":  recSnap("A1", recPos("600000.SH", 100, 12000)),
		"broker": recSnap("A1", recPos("600000.SH", 100, 12000)),
	})
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，应为 200", status)
	}
	if !out.Decision.Publishable || len(out.Decision.Blocking) != 0 || len(out.Decision.Counts) != 0 {
		t.Fatalf("零差异应放行且无计数，得到 %+v", out.Decision)
	}
	if out.Decision.Blocking == nil || out.Decision.Counts == nil {
		t.Fatal("空结果必须是空切片（不是 nil），否则报告序列化不稳定")
	}
}

func TestReconcileEndpoint_CriticalBlocksTCA(t *testing.T) {
	// 本地有 000001.SZ、券商没有 → missing_broker（critical）。
	status, out := postReconcile(t, map[string]any{
		"local":  recSnap("A1", recPos("600000.SH", 100, 12000), recPos("000001.SZ", 200, 3000)),
		"broker": recSnap("A1", recPos("600000.SH", 100, 12000)),
	})
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，应为 200（结论通过 body 表达，不是 4xx）", status)
	}
	if out.Decision.Publishable {
		t.Fatal("存在 critical 差异时不得放行 TCA 发布")
	}
	if len(out.Decision.Blocking) != 1 || out.Decision.Blocking[0].Kind != reconcile.KindMissingBroker {
		t.Fatalf("blocking = %+v，应只有一条 missing_broker", out.Decision.Blocking)
	}
}

func TestReconcileEndpoint_WarningStrictByDefault(t *testing.T) {
	broker := recSnap("A1", recPos("600000.SH", 100, 12000))
	broker.Cash.Total -= 100 // warning
	local := recSnap("A1", recPos("600000.SH", 100, 12000))

	status, strict := postReconcile(t, map[string]any{"local": local, "broker": broker})
	if status != http.StatusOK || strict.Decision.Publishable {
		t.Fatalf("零值策略必须按严格口径拦 warning，状态=%d decision=%+v", status, strict.Decision)
	}
	status, relaxed := postReconcile(t, map[string]any{"local": local, "broker": broker, "allow_warnings": true})
	if status != http.StatusOK || !relaxed.Decision.Publishable {
		t.Fatalf("显式放宽 warning 后应放行，状态=%d decision=%+v", status, relaxed.Decision)
	}
}

func TestReconcileEndpoint_ExternalUnclassifiedRejected(t *testing.T) {
	// 账本侧回传/旧版本报文可能缺分类：走 discrepancies 直传，缺 kind ⇒ 400。
	status, _ := postReconcile(t, map[string]any{
		"discrepancies": []map[string]any{
			{"kind": "ghost_order", "severity": "critical"},
		},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("未分类差异状态码 = %d，应为 400 discrepancy_unclassified", status)
	}
}

func TestReconcileEndpoint_InputGuards(t *testing.T) {
	t.Run("既无快照也无差异", func(t *testing.T) {
		status, _ := postReconcile(t, map[string]any{})
		if status != http.StatusBadRequest {
			t.Fatalf("状态码 = %d，应为 400", status)
		}
	})
	t.Run("只给一侧快照", func(t *testing.T) {
		status, _ := postReconcile(t, map[string]any{"local": recSnap("A1")})
		if status != http.StatusBadRequest {
			t.Fatalf("状态码 = %d，应为 400（两侧都必须给）", status)
		}
	})
	t.Run("账户不一致", func(t *testing.T) {
		status, _ := postReconcile(t, map[string]any{
			"local":  recSnap("A1"),
			"broker": recSnap("A2"),
		})
		if status != http.StatusBadRequest {
			t.Fatalf("状态码 = %d，应为 400（账户不一致是对账输入错误）", status)
		}
	})
}
