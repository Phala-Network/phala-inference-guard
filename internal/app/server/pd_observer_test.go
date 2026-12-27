package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPDStartupRejectsOneSidedOutageAndRecovers(t *testing.T) {
	var down atomic.Bool
	fixture := httptest.NewRecorder()
	writeStartupSGLangMetrics(fixture)
	serve := func(role string, queues ...string) *httptest.Server {
		body := strings.ReplaceAll(fixture.Body.String(), "unified", role)
		if role == "prefill" {
			body = strings.Replace(body, `mode="decode"`, `mode="prefill_compute"`, 1)
		}
		for _, q := range queues {
			body += "# TYPE sglang:" + q + " gauge\nsglang:" + q + `{engine_type="` + role + `",model_name="vendor/startup-model"} 0` + "\n"
		}
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if role == "prefill" && down.Load() {
				http.Error(w, "private", 503)
				return
			}
			_, _ = io.WriteString(w, body)
		}))
	}
	p := serve("prefill", "num_prefill_bootstrap_queue_reqs")
	defer p.Close()
	d := serve("decode", "num_decode_prealloc_queue_reqs", "num_decode_transfer_queue_reqs")
	defer d.Close()
	cfg := testProxyConfig(d.URL)
	cfg.PredictivePrefillMetricsURL = p.URL
	cfg.PredictiveRunningLimit = 64
	cfg.PredictiveObservationPollInterval = 10 * time.Millisecond
	cfg.PredictiveMaximumMetricsAge = 80 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := newDefaultAdmissionServiceContext(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	server := proxyServer{cfg: cfg}
	body, status := server.fetchBackendMetrics(ctx)
	if status != 200 || !strings.Contains(string(body), `engine_type="prefill"`) || !strings.Contains(string(body), `engine_type="decode"`) || strings.Count(string(body), "# TYPE sglang:num_pages gauge") != 1 {
		t.Fatalf("invalid combined metrics status=%d body=%q", status, body)
	}
	down.Store(true)
	waitAdmissionCondition(t, func() bool { return !s.Snapshot(time.Now()).Capacity.Available })
	if b, code := server.fetchBackendMetrics(ctx); code != 502 || b != nil {
		t.Fatalf("partial metrics leaked on loss of prefill: %d %q", code, b)
	}
	down.Store(false)
	waitAdmissionCondition(t, func() bool { return s.Snapshot(time.Now()).Capacity.Available })
}
