package ackstore

// C3（backend-test-validity-audit-remediation-plan，2026-12-12）：把 PgStore 真正
// 接进网关的 PlaceOrder 生命周期。
//
// 背景：`pg_test.go` 只覆盖 Reserve / Load / SaveAck 原语；网关侧的
// 「重放 / 同 ID 不同载荷 / 回执落盘失败 / 拒单跨实例恢复」用例全部跑在
// MemoryAckStore 上。原语的绿不等于链路的绿——回执是否真的落进 PG、落盘
// 失败后重放是否仍报 unknown，只有把两者接起来才能证明。
//
// 需要 `BROKER_TEST_DSN`；未设置时显式 skip（不是假绿）。

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tellurion-broker/internal/gateway"
)

// newGatewayReq 构造一条合法的市价单请求（数量是默认整手 100 的整数倍）。
func newGatewayReq(account, clientOrderID string) gateway.OrderRequest {
	return gateway.OrderRequest{
		ClientOrderID: clientOrderID,
		AccountID:     account,
		Symbol:        "600000",
		Side:          gateway.SideBuy,
		OrderType:     gateway.OrderMarket,
		Quantity:      100,
	}
}

func newPgMock(pool *pgxpool.Pool, account string, opts gateway.MockOptions) *gateway.Mock {
	opts.AccountID = account
	opts.Store = NewPgStore(pool)
	if opts.Cash == 0 {
		opts.Cash = 5000
	}
	if opts.Prices == nil {
		opts.Prices = map[string]float64{"600000": 10}
	}
	return gateway.NewMock(opts)
}

func TestPgStore_MockPlaceOrderPersistsAndReplays(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	account := testAccount(t)
	cleanupAccount(t, pool, account)

	req := newGatewayReq(account, "c-1")
	ack, err := newPgMock(pool, account, gateway.MockOptions{}).PlaceOrder(ctx, req)
	if err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}
	if ack.Status != gateway.OrderFilled || ack.ClientOrderID != "c-1" || ack.BrokerOrderID == "" {
		t.Fatalf("unexpected ack: %+v", ack)
	}
	if ack.IdempotentReplay {
		t.Fatal("fresh order must not be marked as a replay")
	}

	// 回执必须真的落进 PG（不是只活在 Mock 内存里）。
	var status string
	if err := pool.QueryRow(ctx, `
		SELECT ack->>'status' FROM broker.order_acks
		WHERE account_id = $1 AND client_order_id = $2`, account, "c-1").Scan(&status); err != nil {
		t.Fatalf("read persisted ack: %v", err)
	}
	if status != string(gateway.OrderFilled) {
		t.Fatalf("persisted ack status = %q, want %q", status, gateway.OrderFilled)
	}

	// 换一个网关实例（等价于进程重启，只剩 PG）：同 ID 同载荷必须原样重放。
	replayed, err := newPgMock(pool, account, gateway.MockOptions{}).PlaceOrder(ctx, req)
	if err != nil {
		t.Fatalf("replay PlaceOrder: %v", err)
	}
	if !replayed.IdempotentReplay || replayed.Status != gateway.OrderFilled || replayed.BrokerOrderID != ack.BrokerOrderID {
		t.Fatalf("replay ack = %+v, want the original filled ack marked as replay", replayed)
	}

	// 同 ID 不同载荷：必须拒发（ErrDuplicateOrder），且不新增行。
	other := req
	other.Quantity = 200
	if _, err := newPgMock(pool, account, gateway.MockOptions{}).PlaceOrder(ctx, other); !errors.Is(err, gateway.ErrDuplicateOrder) {
		t.Fatalf("changed payload err = %v, want ErrDuplicateOrder", err)
	}
	var rows int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM broker.order_acks
		WHERE account_id = $1 AND client_order_id = $2`, account, "c-1").Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 1 {
		t.Fatalf("rows for c-1 = %d, want 1", rows)
	}
}

// failAckStore 让 SaveAck 在真实 PG 占位之后失败，模拟回执落盘时的存储故障。
// 占位行留在 PG 里是真实的：故障发生时 Reserve 已经提交。
type failAckStore struct {
	inner gateway.AckStore
}

func (f failAckStore) Load(ctx context.Context, accountID, clientOrderID string) (gateway.IdempotencyRecord, bool, error) {
	return f.inner.Load(ctx, accountID, clientOrderID)
}

func (f failAckStore) Reserve(ctx context.Context, accountID, clientOrderID, fingerprint string) (gateway.IdempotencyRecord, bool, error) {
	return f.inner.Reserve(ctx, accountID, clientOrderID, fingerprint)
}

func (f failAckStore) SaveAck(context.Context, string, string, gateway.IdempotencyRecord) error {
	return errors.New("simulated persistence outage")
}

func (f failAckStore) Durable() bool { return f.inner.Durable() }

func TestPgStore_PersistFailureStaysUnknownAcrossInstances(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	account := testAccount(t)
	cleanupAccount(t, pool, account)

	req := newGatewayReq(account, "c-fail")
	m := gateway.NewMock(gateway.MockOptions{
		AccountID: account,
		Cash:      5000,
		Prices:    map[string]float64{"600000": 10},
		Store:     failAckStore{inner: NewPgStore(pool)},
	})
	ack, err := m.PlaceOrder(ctx, req)
	if !errors.Is(err, gateway.ErrUnknownState) {
		t.Fatalf("persist failure err = %v, want ErrUnknownState", err)
	}
	if ack != nil {
		t.Fatalf("persist failure must not report an ack: %+v", ack)
	}

	// 占位必须已在 PG：状态为空，重放只能继续报 unknown，不得重发第二笔。
	rec, found, err := NewPgStore(pool).Load(ctx, account, "c-fail")
	if err != nil || !found {
		t.Fatalf("Load placeholder = (found=%v, err=%v)", found, err)
	}
	if rec.Ack.Status != "" {
		t.Fatalf("placeholder ack status = %q, want empty", rec.Ack.Status)
	}

	replayed, err := newPgMock(pool, account, gateway.MockOptions{}).PlaceOrder(ctx, req)
	if !errors.Is(err, gateway.ErrUnknownState) {
		t.Fatalf("replay after persist failure err = %v, want ErrUnknownState", err)
	}
	if replayed != nil {
		t.Fatalf("replay after persist failure must not report an ack: %+v", replayed)
	}
	var rows int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM broker.order_acks
		WHERE account_id = $1 AND client_order_id = $2`, account, "c-fail").Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 1 {
		t.Fatalf("rows for c-fail = %d, want 1（禁止重发第二笔）", rows)
	}
}

func TestPgStore_RejectedAckRecoveredAcrossInstances(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	account := testAccount(t)
	cleanupAccount(t, pool, account)

	req := newGatewayReq(account, "c-rejected")
	first := newPgMock(pool, account, gateway.MockOptions{
		Reject: func(r gateway.OrderRequest) (string, string) {
			return "risk_blocked", "blocked by the counter"
		},
	})
	ack, err := first.PlaceOrder(ctx, req)
	if !errors.Is(err, gateway.ErrOrderRejected) {
		t.Fatalf("rejected err = %v, want ErrOrderRejected", err)
	}
	if ack == nil || ack.Status != gateway.OrderRejected || ack.Code != "risk_blocked" {
		t.Fatalf("rejected ack = %+v", ack)
	}

	// 新实例不再注入 Reject：重放仍必须是「拒单」，证明结论来自 PG 回执而不是重跑。
	replayed, err := newPgMock(pool, account, gateway.MockOptions{}).PlaceOrder(ctx, req)
	if !errors.Is(err, gateway.ErrOrderRejected) {
		t.Fatalf("replay rejected err = %v, want ErrOrderRejected", err)
	}
	if replayed == nil || !replayed.IdempotentReplay || replayed.Status != gateway.OrderRejected {
		t.Fatalf("replay rejected ack = %+v, want replay of the rejected ack", replayed)
	}
}
