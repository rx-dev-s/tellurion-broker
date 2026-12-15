package gateway

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"tellurion-broker/internal/gateway/lot"
)

// MockOptions 是 Mock 通道的装配参数。
type MockOptions struct {
	// AccountID 是本通道服务的账户；空串表示不校验 accountID（单账户开发态）。
	AccountID string
	// Cash 是初始可用资金。
	Cash float64
	// Now 返回当前时间（默认 time.Now），统一 UTC。
	Now func() time.Time
	// Store 是幂等映射。**nil 时 PlaceOrder 一律返回
	// ErrIdempotencyStoreUnavailable 且不发送**——这是 fail-closed，不是便利默认值。
	Store AckStore
	// Prices 是市价撮合价（按 symbol）。没有价格时市价单只停留在 accepted，
	// 不伪造成交。
	Prices map[string]float64
	// LotSize 是申报数量单位（0 用 lot.DefaultLotSize）。
	LotSize int
	// Reject 是故障注入：返回非空 code 表示柜台明确拒单（用于测试与回放）。
	Reject func(req OrderRequest) (code, reason string)
	// NoAck 是**回执丢失**注入：返回 true 表示这一单已在途，但回执没到手
	// （超时 / 丢包 / 发送后断连），网关没有拿到任何柜台结论。
	//
	// 触发时 `PlaceOrder` 返回 `nil + ErrUnknownState`：既不是「已受理」，更不是
	// 「已成交」；幂等映射里只留占位（无 ack），重放与查单都只能照着占位报未知
	// （v2.0 `I-V36.P5` broker 腿 / `E-V36-2`）。
	// 柜台侧究竟有没有执行**不作断言**——那是查单与对账的事，不是网关能猜的。
	NoAck func(req OrderRequest) bool
}

// Mock 是 BrokerGateway + SettlementQuerier + KillSwitch + HealthChecker 的
// 进程内实现（MockTrader）。
//
// 它只做"转发与确认"：不裁决能不能下，不持有业务表，不猜未知状态。
type Mock struct {
	mu        sync.Mutex
	accountID string
	cash      float64
	now       func() time.Time
	store     AckStore
	prices    map[string]float64
	lotSize   int
	reject    func(OrderRequest) (string, string)
	noAck     func(OrderRequest) bool
	connected bool
	seq       int
	orders    map[string]*OrderState // key: stateKey(clientOrderID)
	fills     []Fill
	positions map[string]*Position
	posGen    map[string]int // symbol → 持仓代次（建仓时 +1，清零不回落）
	fees      Fees
}

// 编译期断言：Mock 必须同时满足四个 port 的**全部**方法。
// 四个 port 的方法集是冻结面（docs/ARCHITECTURE.md §9.6），少一个方法就是
// 实现方全红——与其等到调用方编译失败，不如在这里钉住。
var (
	_ BrokerGateway     = (*Mock)(nil)
	_ SettlementQuerier = (*Mock)(nil)
	_ KillSwitch        = (*Mock)(nil)
	_ HealthChecker     = (*Mock)(nil)
)

// NewMock 构造 Mock 通道（默认已连接）。
func NewMock(opts MockOptions) *Mock {
	m := &Mock{
		accountID: opts.AccountID,
		cash:      opts.Cash,
		now:       opts.Now,
		store:     opts.Store,
		prices:    opts.Prices,
		lotSize:   opts.LotSize,
		reject:    opts.Reject,
		noAck:     opts.NoAck,
		connected: true,
		orders:    make(map[string]*OrderState),
		positions: make(map[string]*Position),
		posGen:    make(map[string]int),
	}
	if m.now == nil {
		m.now = time.Now
	}
	if m.prices == nil {
		m.prices = make(map[string]float64)
	}
	if m.lotSize == 0 {
		m.lotSize = lot.DefaultLotSize
	}
	return m
}

// Connect 标记通道可用。
func (m *Mock) Connect() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = true
}

// Disconnect 模拟断连：之后的写操作一律 ErrChannelDown（且不发送）。
func (m *Mock) Disconnect() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = false
}

// SeedPosition 注入一笔持仓（仅 Mock：用于开发与 kill-switch 验收）。
//
// 每次注入都是**新一代**持仓（代次 +1）：这样 flatten 的 ClientOrderID
// 与上一轮不同，重入时不会命中旧回执。
func (m *Mock) SeedPosition(symbol string, quantity int, avgCost float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.positions[symbol] = &Position{
		AccountID:         m.accountID,
		Symbol:            symbol,
		Quantity:          quantity,
		AvailableQuantity: quantity,
		AvgCost:           avgCost,
		MarketValue:       float64(quantity) * m.priceLocked(symbol),
		AsOf:              m.now().UTC(),
	}
	m.posGen[symbol]++
}

// HealthCheck 见 HealthChecker：只报真实可用性，不报"看起来健康"。
func (m *Mock) HealthCheck(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	ok := m.connected
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: mock channel disconnected", ErrChannelDown)
	}
	return nil
}

// PlaceOrder 见 BrokerGateway。发送前必然先原子占位；占位失败或没拿到发送权就不发送。
//
// **幂等域 = 本通道服务的账户**（m.accountID）+ ClientOrderID，不是请求里的
// AccountID：配置了账户时两者必然相等（validate → checkAccount 拦住不匹配的），
// 所以口径一致；单账户开发态（m.accountID 为空）时域退化为 ClientOrderID 单独，
// 与本通道"只服务一个账户"的事实一致，也与本地订单索引（stateKey）同口径。
func (m *Mock) PlaceOrder(ctx context.Context, req OrderRequest) (*OrderAck, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.validate(req); err != nil {
		return nil, err
	}
	if m.store == nil {
		return nil, fmt.Errorf("%w: no ack store configured", ErrIdempotencyStoreUnavailable)
	}

	fingerprint := Fingerprint(req)
	// 快路径：映射里已有结论就原样还原。重放不需要通道，所以这一读在连接判定之前。
	if rec, found, err := m.store.Load(ctx, m.accountID, req.ClientOrderID); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrIdempotencyStoreUnavailable, err)
	} else if found {
		return replayAck(req, fingerprint, rec)
	}

	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}
	// 原子占位：并发同 ID 只有一个调用拿到发送权，其余走重放分诊。
	if existing, created, err := m.store.Reserve(ctx, m.accountID, req.ClientOrderID, fingerprint); err != nil {
		return nil, fmt.Errorf("%w: reserve: %v", ErrIdempotencyStoreUnavailable, err)
	} else if !created {
		return replayAck(req, fingerprint, existing)
	}

	// 回执丢失：这一单已送出，但没有任何柜台结论。只能报 unknown + nil ack——
	// 回 accepted 等于把「未确认」说成「已受理」，回 filled 等于凭空造成交。
	// 占位已在 Reserve 落下且不再改写，所以重放 / 查单都只能继续报未知。
	if m.noAck != nil && m.noAck(req) {
		return nil, fmt.Errorf("%w: client_order_id %q got no acknowledgement; %s",
			ErrUnknownState, req.ClientOrderID, unknownStateHint)
	}

	ack, err := m.execute(req)
	// 回执必须落盘：落不下就诚实地报"状态未知"（映射里留的是占位，重放也不会重发）。
	if saveErr := m.store.SaveAck(ctx, m.accountID, req.ClientOrderID, IdempotencyRecord{
		RequestFingerprint: fingerprint,
		Ack:                ack,
	}); saveErr != nil {
		return nil, fmt.Errorf("%w: persist ack: %v; %s", ErrUnknownState, saveErr, unknownStateHint)
	}
	return &ack, err
}

// unknownStateHint 是 unknown_state 的强制处置提示（docs/api-schema.md §2.1）：
// 未决不是失败。换 client_order_id 重发会在柜台上留下第二笔，只能先查单。
const unknownStateHint = "do not resend (不得重发，严禁换 client_order_id 重发); query the order first (先查单)"

// replayAck 把已落盘的记录还原成当初的结论：
//   - 同 ID 不同载荷 → ErrDuplicateOrder（绝不发第二笔）；
//   - 只有占位没有回执 → ErrUnknownState（发出途中崩溃，禁止重发）；
//   - 否则返回原 ack + IdempotentReplay，并还原当初的错误（被拒的单重放仍是拒单）。
func replayAck(req OrderRequest, fingerprint string, rec IdempotencyRecord) (*OrderAck, error) {
	if rec.RequestFingerprint != fingerprint {
		return nil, fmt.Errorf("%w: client_order_id %q was used with a different payload", ErrDuplicateOrder, req.ClientOrderID)
	}
	if rec.Ack.Status == "" {
		return nil, fmt.Errorf("%w: client_order_id %q has no acknowledgement; %s", ErrUnknownState, req.ClientOrderID, unknownStateHint)
	}
	ack := rec.Ack
	ack.IdempotentReplay = true
	if err := ackTerminalError(ack); err != nil {
		return &ack, err
	}
	return &ack, nil
}

// ackTerminalError 把已落盘的回执还原成当初的契约错误。
// 只认两种柜台明确结论：拒单与买力不足；其余（受理 / 成交）没有错误。
func ackTerminalError(ack OrderAck) error {
	if ack.Status != OrderRejected {
		return nil
	}
	if ack.Code == "insufficient_buying_power" {
		return fmt.Errorf("%w: %s", ErrInsufficientBuyingPower, ack.Reason)
	}
	return fmt.Errorf("%w: %s (%s)", ErrOrderRejected, ack.Reason, ack.Code)
}

// execute 是"发送并确认"的模拟：只写本地状态与成交，不碰幂等映射。
func (m *Mock) execute(req OrderRequest) (OrderAck, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now().UTC()
	if m.reject != nil {
		if code, reason := m.reject(req); code != "" {
			ack := OrderAck{ClientOrderID: req.ClientOrderID, Status: OrderRejected, AcceptedAt: now, Code: code, Reason: reason}
			m.orders[m.stateKey(req.ClientOrderID)] = &OrderState{
				ClientOrderID: req.ClientOrderID,
				Status:        OrderRejected,
				LastUpdate:    now,
				Code:          code,
				Reason:        reason,
				ArrivalPrice:  capturedPrice(req.ArrivalPrice),
			}
			if code == "insufficient_buying_power" {
				return ack, fmt.Errorf("%w: %s", ErrInsufficientBuyingPower, reason)
			}
			return ack, fmt.Errorf("%w: %s (%s)", ErrOrderRejected, reason, code)
		}
	}

	m.seq++
	brokerOrderID := fmt.Sprintf("MOCK-%06d", m.seq)
	price := m.priceLocked(req.Symbol)
	if req.OrderType == OrderLimit {
		// validate 已由契约 `OrderRequest.Validate` 保证限价单必带有限正价（AD-1），
		// 这里直接取值：缺价在发送前就已 400，走不到撮合。
		price = *req.LimitPrice
	}

	state := &OrderState{
		ClientOrderID:     req.ClientOrderID,
		BrokerOrderID:     brokerOrderID,
		Status:            OrderAccepted,
		RemainingQuantity: req.Quantity,
		LastUpdate:        now,
		ArrivalPrice:      capturedPrice(req.ArrivalPrice),
	}
	m.orders[m.stateKey(req.ClientOrderID)] = state

	ack := OrderAck{
		ClientOrderID: req.ClientOrderID,
		BrokerOrderID: brokerOrderID,
		Status:        OrderAccepted,
		AcceptedAt:    now,
	}

	// Mock 只在有价格且资金够时立即成交；否则停在 accepted，不伪造成交。
	if price <= 0 || req.OrderType != OrderMarket {
		return ack, nil
	}
	if req.Side == SideBuy && float64(req.Quantity)*price > m.cash {
		state.Status = OrderRejected
		state.Code = "insufficient_buying_power"
		state.Reason = "cash is not enough for the market order"
		ack.Status = OrderRejected
		ack.Code = state.Code
		ack.Reason = state.Reason
		return ack, fmt.Errorf("%w: %s", ErrInsufficientBuyingPower, state.Reason)
	}

	m.fillLocked(req, state, price, now)
	ack.Status = OrderFilled
	return ack, nil
}

// fillLocked 记账一笔全量成交（Mock 不分片撮合）。调用方必须持锁。
func (m *Mock) fillLocked(req OrderRequest, state *OrderState, price float64, at time.Time) {
	amount := float64(req.Quantity) * price
	if req.Side == SideBuy {
		m.cash -= amount
		pos := m.positions[req.Symbol]
		if pos == nil {
			pos = &Position{AccountID: req.AccountID, Symbol: req.Symbol}
			m.positions[req.Symbol] = pos
			// 从无到有 = 新一代持仓（flatten 的 ID 靠它区分轮次）。
			m.posGen[req.Symbol]++
		}
		total := float64(pos.Quantity) * pos.AvgCost
		pos.Quantity += req.Quantity
		pos.AvailableQuantity = pos.Quantity
		pos.AvgCost = (total + amount) / float64(pos.Quantity)
	} else {
		m.cash += amount
		if pos := m.positions[req.Symbol]; pos != nil {
			pos.Quantity -= req.Quantity
			pos.AvailableQuantity = pos.Quantity
			if pos.Quantity <= 0 {
				// 清零即删除，但**代次不回落**：重新建仓是新的一代。
				delete(m.positions, req.Symbol)
			}
		}
	}
	if pos := m.positions[req.Symbol]; pos != nil {
		pos.MarketValue = float64(pos.Quantity) * price
		pos.AsOf = at
	}

	state.Status = OrderFilled
	state.FilledQuantity = req.Quantity
	// 成交才有均价（契约 AD-2）：这里写指针，未成交的状态保持 nil，
	// 不能写 0 —— 0 与「未成交」在 wire 上就同形了。
	state.AvgFillPrice = ptrPrice(price)
	state.RemainingQuantity = 0
	state.LastUpdate = at

	m.seq++
	m.fills = append(m.fills, Fill{
		FillID:        fmt.Sprintf("MOCK-F-%06d", m.seq),
		ClientOrderID: req.ClientOrderID,
		BrokerOrderID: state.BrokerOrderID,
		Symbol:        req.Symbol,
		Side:          req.Side,
		Quantity:      req.Quantity,
		Price:         price,
		FilledAt:      at,
	})
}

// CancelOrder 见 BrokerGateway：已撤再撤 → 同终态 + nil。
func (m *Mock) CancelOrder(ctx context.Context, req CancelRequest) (*OrderState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.ClientOrderID == "" && req.BrokerOrderID == "" {
		return nil, fmt.Errorf("%w: client_order_id or broker_order_id is required", ErrInvalidOrder)
	}
	if req.ClientOrderID == "" {
		return nil, fmt.Errorf("%w: cancel by broker_order_id is not supported by Mock", ErrNotSupported)
	}
	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	state, ok := m.orders[m.stateKey(req.ClientOrderID)]
	if !ok {
		// 本地没有状态 ≠ 从未发送。幂等映射里有记录，就说明这一单可能已经发出去了
		// （另一个进程占的位，或本进程重启后本地状态丢了）——此时报 order_not_found
		// 等于伪造「网关能证明从未发送」这个判据，调用方会据此换新 ID 重发，
		// 柜台就是两笔。与 QueryOrder 同一口径（docs/api-schema.md §2、dataflow.md §4-1）。
		if m.store != nil {
			if _, found, err := m.store.Load(ctx, m.accountID, req.ClientOrderID); err != nil {
				// 读映射失败 = 本仓自己的幂等存储不可用，不是「柜台侧不可达」：
				// 报 channel_down 会让调用方按线路故障处置，而这一单可能已在柜台上。
				return nil, fmt.Errorf("%w: %v", ErrIdempotencyStoreUnavailable, err)
			} else if found {
				return nil, fmt.Errorf("%w: client_order_id %q may already be at the counter; %s", ErrUnknownState, req.ClientOrderID, unknownStateHint)
			}
		}
		return nil, fmt.Errorf("%w: %s", ErrOrderNotFound, req.ClientOrderID)
	}
	switch state.Status {
	case OrderCancelled:
		out := *state
		return &out, nil
	case OrderFilled, OrderRejected, OrderExpired:
		return nil, fmt.Errorf("%w: %s is %s", ErrOrderNotCancelable, req.ClientOrderID, state.Status)
	}

	now := m.now().UTC()
	state.Status = OrderCancelled
	state.RemainingQuantity = 0
	state.LastUpdate = now
	out := *state
	return &out, nil
}

// QueryOrder 见 BrokerGateway。
//
// 两个来源：
//  1. 本地订单状态（这个进程真正处理过的那一笔）；
//  2. 幂等映射里有记录、但本地没有状态（另一个进程写的，或本进程写完回执
//     后本地状态已丢）→ `unknown` + `nil`（docs/ARCHITECTURE.md §9.2 冻结表：
//     "查不到但可能已送达 → OrderState{Status: unknown} + nil"）。
//  3. 两处都没有 → ErrOrderNotFound（**能证明**从未发送过这个 ID）。
func (m *Mock) QueryOrder(ctx context.Context, clientOrderID string) (*OrderState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if clientOrderID == "" {
		return nil, fmt.Errorf("%w: client_order_id is required", ErrInvalidOrder)
	}
	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}

	m.mu.Lock()
	if state, ok := m.orders[m.stateKey(clientOrderID)]; ok {
		out := *state
		m.mu.Unlock()
		return &out, nil
	}
	m.mu.Unlock()

	// 映射里有记录就说明**可能已经发出去了** → unknown（不是 not_found：
	// not_found 的判据是"网关能证明从未发送过该 ID"）。单账户开发态也要查：
	// 判重域与本地索引同口径（都用 m.accountID），不查就是把"可能已发出"
	// 误报成"从未发出"。
	if m.store != nil {
		_, found, err := m.store.Load(ctx, m.accountID, clientOrderID)
		if err != nil {
			// 同 CancelOrder：映射读不出来是存储不可用，不是通道断（R10）。
			return nil, fmt.Errorf("%w: %v", ErrIdempotencyStoreUnavailable, err)
		}
		if found {
			// 到达价不回带：这一笔不是本进程处理过的，就没有捕获事实可透传；
			// 空着（未覆盖）是诚实的，填 0 或拿别的价顶替不是。
			return &OrderState{
				ClientOrderID: clientOrderID,
				Status:        OrderUnknown,
				LastUpdate:    m.now().UTC(),
			}, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrOrderNotFound, clientOrderID)
}

// QueryPositions 见 BrokerGateway：空仓返回 `[]`。
func (m *Mock) QueryPositions(ctx context.Context, accountID string) ([]Position, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.checkAccount(accountID); err != nil {
		return nil, err
	}
	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]Position, 0, len(m.positions))
	for _, p := range m.positions {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out, nil
}

// QueryAccount 见 BrokerGateway。
func (m *Mock) QueryAccount(ctx context.Context, accountID string) (*AccountSnapshot, error) {
	return m.snapshot(ctx, accountID, time.Time{})
}

// QuerySettlement 见 SettlementQuerier：同一形状，`asOf` 只是快照时间。
func (m *Mock) QuerySettlement(ctx context.Context, accountID string, asOf time.Time) (*AccountSnapshot, error) {
	return m.snapshot(ctx, accountID, asOf)
}

func (m *Mock) snapshot(ctx context.Context, accountID string, asOf time.Time) (*AccountSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.checkAccount(accountID); err != nil {
		return nil, err
	}
	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	positions := make([]Position, 0, len(m.positions))
	marketValue := 0.0
	for _, p := range m.positions {
		positions = append(positions, *p)
		marketValue += p.MarketValue
	}
	sort.Slice(positions, func(i, j int) bool { return positions[i].Symbol < positions[j].Symbol })

	at := asOf
	if at.IsZero() {
		at = m.now().UTC()
	} else {
		at = at.UTC()
	}
	acct := m.accountID
	if acct == "" {
		acct = accountID
	}
	return &AccountSnapshot{
		AccountID:   acct,
		AsOf:        at,
		Cash:        Cash{Total: m.cash, Available: m.cash},
		TotalAssets: m.cash + marketValue,
		Positions:   positions,
		Fees:        m.fees,
	}, nil
}

// QueryFills 见 BrokerGateway：`since` 含边界，按 (FilledAt, FillID) 升序。
func (m *Mock) QueryFills(ctx context.Context, accountID string, since time.Time) ([]Fill, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.checkAccount(accountID); err != nil {
		return nil, err
	}
	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}

	m.mu.Lock()
	out := make([]Fill, 0, len(m.fills))
	for _, f := range m.fills {
		if !since.IsZero() && f.FilledAt.Before(since) {
			continue
		}
		out = append(out, f)
	}
	m.mu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		if !out[i].FilledAt.Equal(out[j].FilledAt) {
			return out[i].FilledAt.Before(out[j].FilledAt)
		}
		return out[i].FillID < out[j].FillID
	})
	return out, nil
}

// EmergencyFlatten 见 KillSwitch：只把**真实成交**的持仓写进 Sold，
// 其余一律进 Skipped（绝不伪造成功）。
//
// 重入幂等靠**持仓代次**（posGen）而不是"卖过就删行"：
// 同一笔持仓反复 flatten 用同一个 ClientOrderID → 重放，不重复下单；
// 这笔持仓卖掉后**又买回来**（代次 +1）→ 新 ID，真下单。
// 若 ID 只由 (symbol, qty) 组成，第二轮的 flatten 会拿到上一轮的旧回执
// 并把它当成"本次已卖出"——那就是在**伪造成功**。
func (m *Mock) EmergencyFlatten(ctx context.Context, reason string) (*EmergencyFlattenResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !m.isConnected() {
		return nil, fmt.Errorf("%w: mock channel is down", ErrChannelDown)
	}

	started := m.now().UTC()
	positions, err := m.QueryPositions(ctx, m.accountID)
	if err != nil {
		return nil, err
	}

	result := &EmergencyFlattenResult{
		Sold:      make([]FlattenedPosition, 0, len(positions)),
		Skipped:   make([]SkippedPosition, 0, len(positions)),
		StartedAt: started,
		Reason:    reason,
	}
	// skip 记录一条「本次没能确认清掉」的持仓：AccountID / Symbol / Quantity 取自
	// 当前持仓快照，reason 是该条的未确认原因。
	skip := func(p Position, why string) {
		result.Skipped = append(result.Skipped, SkippedPosition{
			AccountID: p.AccountID,
			Symbol:    p.Symbol,
			Quantity:  p.Quantity,
			Reason:    why,
		})
	}
	for _, p := range positions {
		if p.Quantity <= 0 {
			continue
		}
		// 重入幂等：ID 由 (symbol, 持仓代次, 数量) 决定。
		clientOrderID := fmt.Sprintf("flatten:%s:%d:%d", p.Symbol, m.positionGeneration(p.Symbol), p.Quantity)
		ack, err := m.PlaceOrder(ctx, OrderRequest{
			ClientOrderID: clientOrderID,
			AccountID:     p.AccountID,
			Symbol:        p.Symbol,
			Side:          SideSell,
			OrderType:     OrderMarket,
			Quantity:      p.Quantity,
		})
		if err != nil {
			why := err.Error()
			if ack != nil && ack.Code != "" {
				why = ack.Code + ": " + ack.Reason
			}
			skip(p, why)
			continue
		}
		if ack.IdempotentReplay {
			// 这笔 ID 之前已经下过：那一单不是为**当前**持仓下的，
			// 不能拿它当"本次清仓成功"的凭据。
			skip(p, "not confirmed: replay of an earlier flatten order")
			continue
		}
		if ack.Status != OrderFilled {
			skip(p, "not confirmed: status="+string(ack.Status))
			continue
		}
		state, qerr := m.QueryOrder(ctx, clientOrderID)
		if qerr != nil {
			skip(p, "not confirmed: "+qerr.Error())
			continue
		}
		if state.AvgFillPrice == nil {
			// 契约 AD-2：`filled` 必须带 >0 的均价。走到这里说明不变量被破
			// （状态机以外的写入 / 旧记录）。不能拿 0 顶替——那正是「未成交」的形状，
			// 会把一笔没有成交依据的持仓写成 `sold`；只能记为未确认。
			skip(p, "not confirmed: filled order has no avg_fill_price")
			continue
		}
		result.Sold = append(result.Sold, FlattenedPosition{
			AccountID:     p.AccountID,
			Symbol:        p.Symbol,
			Quantity:      p.Quantity,
			ClientOrderID: clientOrderID,
			BrokerOrderID: state.BrokerOrderID,
			AvgFillPrice:  *state.AvgFillPrice,
			FilledAt:      state.LastUpdate,
		})
		result.SoldTotal += p.Quantity
	}
	result.CompletedAt = m.now().UTC()
	return result, nil
}

// positionGeneration 返回某标的的持仓代次：持仓从"没有"变成"有"时 +1。
// 卖掉清零后**不回落**——重新建仓是新的一代，ID 才能与上一轮区分开。
func (m *Mock) positionGeneration(symbol string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.posGen[symbol]
}

func (m *Mock) validate(req OrderRequest) error {
	if req.ClientOrderID == "" {
		return fmt.Errorf("%w: client_order_id is required", ErrInvalidOrder)
	}
	// 单账户开发态（未配置通道账户）不校验账户，空账户合法；
	// 配置了账户时，空账户 = 参数不合法（缺必填项）。
	if req.AccountID == "" && m.accountID != "" {
		return fmt.Errorf("%w: account_id is required", ErrInvalidOrder)
	}
	if err := m.checkAccount(req.AccountID); err != nil {
		return err
	}
	if req.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidOrder)
	}
	if sized := lot.ValidateQuantity(req.Quantity, m.lotSize); !sized.OK() {
		return fmt.Errorf("%w: %s", ErrInvalidOrder, sized.Detail)
	}
	// 限价 / 市价与 `limit_price` 的交叉校验**只有一份**，在契约
	// `OrderRequest.Validate`（AD-1，contracts v0.17.0）。本仓只做两件事：
	// 先让契约拒，再把拒绝**归因**到可区分的 wire 码（补价 / 去价是相反的修法）。
	if err := req.Validate(); err != nil {
		return classifyContractReject(req, err)
	}
	return nil
}

// classifyContractReject 把契约 `Validate` 的拒绝归因成可区分的哨兵。
//
// 只在契约**已经拒绝**之后调用：判据仍然只有契约一处，这里绝不绕过 gate 放行，
// 也绝不放宽契约；它只回答「拒的是哪条不变量」，让 400 能区分
// 「市价单带价」（`ErrLimitPriceNotAllowed`）与「限价单缺价」（`ErrLimitPriceRequired`）。
//
// 归因方式是「只改委托价再校一次」：副本过了，说明**唯一**的错就是委托价。
// 多个字段同时违规时仍归 `invalid_order`（不猜）——这样 code 与 message 永远讲同一件事，
// 调用方按 code 改了价却还收到 400 的情况不会发生。
func classifyContractReject(req OrderRequest, cause error) error {
	switch req.OrderType {
	case OrderLimit:
		if req.LimitPrice == nil || !usableLimitPrice(*req.LimitPrice) {
			probe := req
			probe.LimitPrice = ptrPrice(1) // 任意有限正数：只为让「委托价」这一项合规
			if probe.Validate() == nil {
				return fmt.Errorf("%w: %v", ErrLimitPriceRequired, cause)
			}
		}
	case OrderMarket:
		if req.LimitPrice != nil {
			probe := req
			probe.LimitPrice = nil
			if probe.Validate() == nil {
				return fmt.Errorf("%w: %v", ErrLimitPriceNotAllowed, cause)
			}
		}
	}
	return fmt.Errorf("%w: %v", ErrInvalidOrder, cause)
}

// usableLimitPrice 判限价单的委托价是否可用：有限且 > 0（NaN 天然不满足 `> 0`）。
func usableLimitPrice(v float64) bool {
	return v > 0 && !math.IsInf(v, 0)
}

// capturedPrice 把调用方捕获的到达价复制进通道状态：nil 原样返回（不写键 = 未覆盖），
// 有值则复制一份，避免通道的订单记录随调用方后续改动而变。**不推算**：
// 无捕获就是 nil，绝不用成交价 / 收盘价 / 0 顶替。
func capturedPrice(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// ptrPrice 把已确认的成交价写成指针（契约 AD-2）：成交才有均价，nil 是「未成交」，
// 0 不是均价。只在真有成交时调用。
func ptrPrice(v float64) *float64 {
	return &v
}

func (m *Mock) checkAccount(accountID string) error {
	m.mu.Lock()
	want := m.accountID
	m.mu.Unlock()
	if want == "" || accountID == want {
		return nil
	}
	return fmt.Errorf("%w: %q is not served by this channel (%q)", ErrAccountMismatch, accountID, want)
}

func (m *Mock) isConnected() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.connected
}

// priceLocked 返回撮合价（无价格时 0 = 不撮合）。调用方必须持锁。
func (m *Mock) priceLocked(symbol string) float64 {
	return m.prices[symbol]
}

func orderKey(accountID, clientOrderID string) string {
	return accountID + "\x00" + clientOrderID
}

// stateKey 定位本地订单状态：口径与幂等映射**完全一致**（都用本通道服务的
// 账户 m.accountID + ClientOrderID），这样 QueryOrder / CancelOrder（两者都
// 不带账户参数）查得到 PlaceOrder 写下的那一笔。
//
// 单账户开发态（m.accountID 为空）时退化为只按 clientOrderID 索引。
func (m *Mock) stateKey(clientOrderID string) string {
	if m.accountID == "" {
		return clientOrderID
	}
	return orderKey(m.accountID, clientOrderID)
}

// MemoryAckStore 是 AckStore 的进程内实现（开发 / 测试用；**Durable=false**，
// 因此进不了 XTPTrader 的装配闸）。生产用 internal/ackstore 的 PgStore。
type MemoryAckStore struct {
	mu      sync.Mutex
	records map[string]IdempotencyRecord
}

// NewMemoryAckStore 构造内存幂等映射。
func NewMemoryAckStore() *MemoryAckStore {
	return &MemoryAckStore{records: make(map[string]IdempotencyRecord)}
}

// Load 见 AckStore。
func (s *MemoryAckStore) Load(ctx context.Context, accountID, clientOrderID string) (IdempotencyRecord, bool, error) {
	if err := ctx.Err(); err != nil {
		return IdempotencyRecord{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[orderKey(accountID, clientOrderID)]
	return rec, ok, nil
}

// Reserve 见 AckStore：「查未命中 + 写占位」在同一临界区内完成。
func (s *MemoryAckStore) Reserve(ctx context.Context, accountID, clientOrderID, fingerprint string) (IdempotencyRecord, bool, error) {
	if err := ctx.Err(); err != nil {
		return IdempotencyRecord{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := orderKey(accountID, clientOrderID)
	if rec, ok := s.records[key]; ok {
		return rec, false, nil
	}
	rec := IdempotencyRecord{
		RequestFingerprint: fingerprint,
		Ack:                OrderAck{ClientOrderID: clientOrderID},
	}
	s.records[key] = rec
	return rec, true, nil
}

// SaveAck 见 AckStore：没有占位就报错，绝不静默插入。
func (s *MemoryAckStore) SaveAck(ctx context.Context, accountID, clientOrderID string, rec IdempotencyRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := orderKey(accountID, clientOrderID)
	existing, ok := s.records[key]
	if !ok {
		return fmt.Errorf("ack store: no reservation for account %q client order %q", accountID, clientOrderID)
	}
	// 指纹属于占位，回执写入不得改写它（否则「同 ID 不同载荷」的判据会被洗掉）。
	rec.RequestFingerprint = existing.RequestFingerprint
	s.records[key] = rec
	return nil
}

// Durable 见 AckStore：内存不跨重启。
func (s *MemoryAckStore) Durable() bool { return false }
