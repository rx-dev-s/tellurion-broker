// Command brokergateway 是 tellurion-broker 的服务入口（ADR-036 G0/G1）。
//
// 暴露三块面：`/healthz`（唯一探针，就绪 = 装配闸通过）、`/version`（含只读
// `channel` 标识，供 core 启动期核对）以及挂载在 `/api/broker/` 下的订单 /
// 查询 / 对账 HTTP 面（SVC-BROKER-G1；写侧要求 `BROKER_SERVICE_TOKEN`，未设
// 即关闭写面）。HTTP 面复用 internal/gateway 的 BrokerGateway /
// SettlementQuerier / KillSwitch / HealthChecker 四个 port。
//
// 本进程不接真实柜台：XTP 全量适配器按 ADR 0003 ⏸ 挂起；Mock 只做转发与
// 确认，不做风控裁决，不持有订单真相。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	kitotel "github.com/ruoxizhnya/tellurion-kit/otel"

	"tellurion-broker/internal/ackstore"
	"tellurion-broker/internal/gateway"
	"tellurion-broker/internal/httpapi"
)

var (
	Version   = "dev"
	Commit    = "none"
	BuildTime = "unknown"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8091", "listen address")
	accountID := flag.String("account-id", "mock", "account id served by the mock channel")
	cash := flag.Float64("cash", 100_000_000, "initial mock cash")
	mockPrices := flag.String("mock-prices", "", "mock reference prices, e.g. 000001=12.5,600000=8.2 (empty = market orders stay accepted)")
	flag.Parse()

	// ADR-054 D5：追踪初始化。没有 OTEL_EXPORTER_OTLP_ENDPOINT 时是 no-op
	// （不导出但装 propagator，traceparent 在这一跳不断）；失败只降级为无追踪。
	shutdownTracing, traceErr := kitotel.Init(context.Background(), kitotel.ConfigFromEnv("broker-service"))
	if traceErr != nil {
		log.Printf("brokergateway: tracing disabled (init failed): %v", traceErr)
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	prices, err := parseMockPrices(*mockPrices)
	if err != nil {
		log.Fatalf("brokergateway: mock prices: %v", err)
	}

	// 幂等映射：默认内存实现（不接真钱，XTP 装配闸要求 Durable=true）；
	// 给了 BROKER_DATABASE_DSN 就用持久实现，并启动保留期清理（G2）。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var store gateway.AckStore = gateway.NewMemoryAckStore()
	if dsn := os.Getenv("BROKER_DATABASE_DSN"); dsn != "" {
		pool, err := connectAndMigrate(ctx, dsn)
		if err != nil {
			log.Fatalf("brokergateway: idempotency store: %v", err)
		}
		defer pool.Close()
		store = ackstore.NewPgStore(pool)
		go runRetentionCleanup(ctx, pool)
		log.Printf("brokergateway: idempotency store = postgres, acked retention = %v", ackstore.DefaultRetention)
	}

	mock := gateway.NewMock(gateway.MockOptions{
		AccountID: *accountID,
		Cash:      *cash,
		Store:     store,
		Prices:    prices,
	})

	// 版本化订单 HTTP 面（G1）：写侧要求 BROKER_SERVICE_TOKEN，未设即关闭写面。
	writeToken := os.Getenv("BROKER_SERVICE_TOKEN")
	if writeToken == "" {
		log.Printf("brokergateway: BROKER_SERVICE_TOKEN not set; write endpoints are disabled")
	}

	srv := &http.Server{
		Addr: *addr,
		// ADR-054 D5：追踪包在最外层 —— /healthz、/version 与订单面都要有 span。
		Handler:           newHandler(mock, writeToken),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("brokergateway: listening on %s (mock account=%s, order API = /api/broker)", *addr, *accountID)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("brokergateway: listen: %v", err)
	}
}

// newHandler 是进程对外的 handler：追踪在最外层，路由在内。
//
// 单独成函数（而不是在 main 里就地包一层）是为了让「主链路真的装了追踪」
// 可被测试钉住 —— 测试调用的必须是生产同一条装配路径。
func newHandler(mock *gateway.Mock, writeToken string) http.Handler {
	return kitotel.Handler("broker-service")(newRouter(mock, writeToken))
}

// newRouter 组装网关的 HTTP 面：`/healthz`（唯一探针）、`/version`（通道标识）
// 与 `/api/broker/` 订单面。
//
// 单独成函数是为了让「接线本身」可被测试（`main_test.go` 的追踪判据），
// 而不是只能靠起进程看。
func newRouter(mock *gateway.Mock, writeToken string) *http.ServeMux {
	const (
		healthzPath = "/healthz"
		versionPath = "/version"
	)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+healthzPath, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := mock.HealthCheck(ctx); err != nil {
			http.Error(w, `{"status":"down","reason":"channel_unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET "+versionPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"service": "brokergateway",
			"version": Version,
			"commit":  Commit,
			"built":   BuildTime,
			// channel 是**只读的通道性质标识**，供 core 启动期核对
			// 「声明 live 但对端其实是 mock」这类错配。它不改变撮合行为：
			// 本进程当前固定是内存 Mock（XTP 未接，受 X6c 阻塞）；接线真实
			// 柜台时必须同步改成 "live"，否则 core 会拒绝把它当 live 用。
			"channel": "mock",
		})
	})

	api := httpapi.New(httpapi.Config{
		Gateway:    mock,
		Settlement: mock,
		KillSwitch: mock,
		WriteToken: writeToken,
	})
	mux.Handle("/api/broker/", api.Handler())
	return mux
}

// parseMockPrices 解析 `-mock-prices` 的 `SYM=PX,SYM=PX` 形式。
//
// 为什么需要：Mock 的市价撮合价来自 `MockOptions.Prices`，没有价格时市价单
// 按既定语义只停在 accepted（不伪造成交）。真进程对拍（SVC-BROKER-G3 步骤 2）
// 必须能把参考价喂进服务，否则对拍只能跑出「受理 ≠ 成交」的形态。
func parseMockPrices(raw string) (map[string]float64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	out := make(map[string]float64)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		kv := strings.SplitN(item, "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("want SYM=PX, got %q", item)
		}
		sym := strings.TrimSpace(kv[0])
		if sym == "" {
			return nil, fmt.Errorf("empty symbol in %q", item)
		}
		px, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64)
		if err != nil || px <= 0 {
			return nil, fmt.Errorf("invalid price in %q", item)
		}
		out[sym] = px
	}
	return out, nil
}

// connectAndMigrate 建池并执行本仓唯一的 DDL（幂等、无版本表）。
func connectAndMigrate(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(connectCtx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, err
	}
	migrateCtx, cancelMigrate := context.WithTimeout(ctx, 30*time.Second)
	defer cancelMigrate()
	if err := ackstore.Migrate(migrateCtx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// cleanupInterval 是进程内保留期清理的周期（裁决 ⑨：只删已回执行，单批 ≤ 5000）。
const cleanupInterval = 24 * time.Hour

// runRetentionCleanup 是本仓选定的清理作业形态：**进程内周期任务**。
//
// 理由：本仓是单副本服务、PG 连接池已在手、不需要额外调度框架与多副本互斥；
// 首次执行在启动后一个周期（不在启动时扫表，避免拖慢就绪）。若将来多副本，
// 需先补分布式互斥再复制本作业——删除是幂等的，但并发跑会白做重复扫描。
func runRetentionCleanup(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := ackstore.CleanupAcked(ctx, pool, ackstore.DefaultRetention)
			if err != nil {
				log.Printf("brokergateway: retention cleanup failed: %v", err)
				continue
			}
			if n > 0 {
				log.Printf("brokergateway: retention cleanup deleted %d acked rows", n)
			}
		}
	}
}
