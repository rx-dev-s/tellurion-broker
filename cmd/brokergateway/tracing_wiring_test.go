package main

// ADR-054 D5 的 broker 接线判据：追踪包在进程 handler 最外层，入站
// traceparent 优先。断言「响应头 X-Trace-ID == 入站 traceparent 的 trace_id」
// 同时证明中间件在链上、提取生效、回写生效 —— 只断言「有个 32 位十六进制」
// 会放过「自己新起一条 trace」这种断链形态。
//
// 探针选 /healthz：它只证明装配闸通过，不依赖 PG。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	kitotel "github.com/ruoxizhnya/tellurion-kit/otel"

	"tellurion-broker/internal/gateway"
)

const tracingParent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestHandlerWiresTracing(t *testing.T) {
	shutdown, err := kitotel.Init(context.Background(), kitotel.Config{ServiceName: "broker-service"})
	if err != nil {
		t.Fatalf("init tracing: %v", err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	mock := gateway.NewMock(gateway.MockOptions{
		AccountID: "mock",
		Cash:      1_000_000,
		Store:     gateway.NewMemoryAckStore(),
	})
	h := newHandler(mock, "")

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("traceparent", tracingParent)
	req.Header.Set("X-Request-ID", "rid-broker-trace-1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", w.Code)
	}
	traceID := w.Header().Get(kitotel.TraceIDHeader)
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(traceID) {
		t.Fatalf("X-Trace-ID = %q, want 32 hex chars", traceID)
	}
	if traceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("trace_id = %q, 入站 traceparent 必须成为本请求的 trace_id（否则链路在这一跳断掉）", traceID)
	}
}
