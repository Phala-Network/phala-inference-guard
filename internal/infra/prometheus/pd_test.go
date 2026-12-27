package prometheus

import (
	"strings"
	"testing"
)

func TestPairedSGLangAdmission(t *testing.T) {
	const queue = "\n# TYPE sglang:QUEUE gauge\nsglang:QUEUE{engine_type=\"ROLE\",model_name=\"meta/test-model\"} 2\n"
	q := func(role, name string) string {
		return strings.NewReplacer("ROLE", role, "sglang:QUEUE", name).Replace(queue)
	}
	metrics := coherentSGLangFixture()
	d := strings.ReplaceAll(metrics, "unified", "decode") + q("decode", decodeTransfer) + q("decode", decodePrealloc)
	p := strings.NewReplacer("unified", "prefill", `mode="decode"`, `mode="prefill_compute"`, "} 100\n", "} 901\n").Replace(metrics) + q("prefill", prefillBootstrap)
	sample, err := parsePair(d, p)
	if err != nil || sample.Waiting != 4 || sample.Generation != 100 || sample.PrefillCompute != 901 || !sample.PrefillComputeValid || !sample.ModelNameValid {
		t.Fatalf("incorrect attribution or double counted pending work: %+v %v", sample, err)
	}
	if ParseSample(d).ModelNameValid || ParseSample(p).ModelNameValid {
		t.Fatal("one isolated worker was treated as a unified backend")
	}
	for name, pair := range map[string][2]string{
		"swapped": {p, d}, "missing": {d, ""}, "duplicate": {d, d}, "mixed": {d, p + metrics},
		"wrong_model":      {d, strings.ReplaceAll(p, "meta/test-model", "other")},
		"wrong_queue_role": {strings.Replace(d, decodeTransfer+`{engine_type="decode"`, decodeTransfer+`{engine_type="prefill"`, 1), p},
		"partial":          {strings.ReplaceAll(d, decodeTransfer, "ignored"), p},
		"bad_gauge":        {strings.ReplaceAll(d, "} 2\n", "} -1\n"), p},
		"dp_mismatch":      {strings.Replace(d, `tp_rank="0"`, `dp_rank="1"`, 1), p},
		"other_backend":    {d, p + "\nvllm:num_requests_running 4\n"},
	} {
		if _, err := parsePair(pair[0], pair[1]); err == nil {
			t.Errorf("%s accepted an incoherent pair", name)
		}
	}
}
