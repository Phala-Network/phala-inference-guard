package prometheus

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"

	"github.com/Phala-Network/phala-inference-guard/internal/runtime/telemetry"
)

const (
	prefillBootstrap = "sglang:num_prefill_bootstrap_queue_reqs"
	decodePrealloc   = "sglang:num_decode_prealloc_queue_reqs"
	decodeTransfer   = "sglang:num_decode_transfer_queue_reqs"
)

// FetchObservation never infers PD from a lone worker. The default path still
// requires one unified scheduler; PD needs two independent, fresh scrapes.
func FetchObservation(ctx context.Context, client *http.Client, metricsURL, prefillURL string) (telemetry.Sample, error) {
	if prefillURL == "" {
		return FetchSampleContext(ctx, client, metricsURL)
	}
	sample, _, _, err := fetchPair(ctx, client, metricsURL, prefillURL)
	return sample, err
}

func fetchPair(ctx context.Context, client *http.Client, decodeURL, prefillURL string) (telemetry.Sample, string, string, error) {
	// Bound the pair by one request timeout, including a slow/unavailable half.
	c := &http.Client{Transport: client.Transport, Timeout: client.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	var wg sync.WaitGroup
	var prefill string
	var pErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		prefill, pErr = fetchMetrics(ctx, c, prefillURL)
	}()
	decode, dErr := fetchMetrics(ctx, c, decodeURL)
	wg.Wait()
	if err := errors.Join(dErr, pErr); err != nil {
		return telemetry.Sample{}, "", "", err
	}
	sample, err := parsePair(decode, prefill)
	return sample, decode, prefill, err
}

func parsePair(decode, prefill string) (telemetry.Sample, error) {
	d, okD := pdWorker(decode, "decode", decodePrealloc, decodeTransfer)
	p, okP := pdWorker(prefill, "prefill", prefillBootstrap)
	if !okD || !okP || d.ModelName != p.ModelName || p.Preemptions > math.MaxUint64-d.Preemptions {
		return telemetry.Sample{}, errors.New("incoherent SGLang PD pair")
	}
	// Decode owns sequence slots. While P computes, D normally records the
	// same request in its transfer queue. Never sum the two schedulers or
	// add host-receive (a subset of transfer). Use D's runtime epoch and KV.
	d.Waiting = max(d.Waiting, p.Waiting)
	d.Preemptions += p.Preemptions
	d.PrefillCompute, d.PrefillComputeValid = p.PrefillCompute, p.PrefillComputeValid
	d.CacheQueryTokens, d.CacheHitTokens, d.CacheTokensValid = p.CacheQueryTokens, p.CacheHitTokens, p.CacheTokensValid
	return d, nil
}

func pdWorker(text, role string, queues ...string) (telemetry.Sample, bool) {
	idx := newMetricIndex(text, indexedAdmissionMetrics)
	s := parseSGLangSample(idx, role)
	if idx.hasAny(vllmAdmissionSignatures...) || !s.ModelNameValid || !s.RunningValid || !s.WaitingValid ||
		!s.GenerationValid || !s.PreemptionsValid || s.Running < 0 || s.Waiting < 0 {
		return telemetry.Sample{}, false
	}
	dp, _ := idx.requiredUniqueLabel(sglangStaticIdentityMetrics, "dp_rank")
	for _, name := range []string{prefillBootstrap, decodePrealloc, decodeTransfer, "sglang:num_retracted_reqs"} {
		for _, item := range idx.samples[name] {
			if !item.labelsValid || item.labels["model_name"] != s.ModelName || item.labels["engine_type"] != role || item.labels["dp_rank"] != dp {
				return telemetry.Sample{}, false
			}
		}
	}
	for _, name := range queues {
		v, present := idx.maximum(name, func(labels map[string]string) bool { return labels["priority"] == "" })
		// A cold multiprocess worker may not have emitted any queue gauges
		// yet. A partial snapshot once request gauges exist is not idle.
		n, valid := parseSGLangRequestGauge(idx, name, v, present)
		if !valid || (!present && idx.hasSamples("sglang:num_queue_reqs")) || n < 0 || n > math.MaxInt-s.Waiting {
			return telemetry.Sample{}, false
		}
		s.Waiting += n
	}
	applyRuntimeEpoch(idx, &s)
	return s, s.Running <= math.MaxInt-s.Waiting
}

// FetchPDMetrics exposes one authenticated scrape. Keep the original D body
// and append only role-labelled SGLang data from P. Process and exporter
// metrics without a role would collide; HELP/TYPE must not be repeated.
func FetchPDMetrics(ctx context.Context, client *http.Client, decodeURL, prefillURL string) ([]byte, error) {
	_, d, p, err := fetchPair(ctx, client, decodeURL, prefillURL)
	if err != nil {
		return nil, err
	}
	body := make([]byte, 0, len(d)+len(p)+1)
	body = append(body, d...)
	body = append(body, '\n')
	forEachPrometheusLine(p, func(line string) {
		if !strings.HasPrefix(line, "sglang:") {
			return
		}
		open, close := strings.IndexByte(line, '{'), strings.LastIndexByte(line, '}')
		if open < 0 || close <= open {
			return
		}
		labels, valid := parseLabelSet(line[open+1 : close])
		if valid && labels["engine_type"] == "prefill" {
			body = append(body, line...)
			body = append(body, '\n')
		}
	})
	return body, nil
}
