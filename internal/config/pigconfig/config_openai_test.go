package pigconfig

import (
	"testing"
	"time"
)

func TestLoadOpenAIConfigDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.APIAuthEnabled {
		t.Fatalf("APIAuthEnabled = true without TOKEN, want false")
	}
	if !cfg.UpstreamErrorClassificationEnabled {
		t.Fatalf("UpstreamErrorClassificationEnabled = false, want true")
	}
	if !cfg.AttestationEnabled {
		t.Fatalf("AttestationEnabled = false, want true")
	}
	if cfg.AttestationNVIDIACommandTimeout != 30*time.Second {
		t.Fatalf("AttestationNVIDIACommandTimeout = %s, want 30s", cfg.AttestationNVIDIACommandTimeout)
	}
	if cfg.AttestationDstackTimeout != 20*time.Second {
		t.Fatalf("AttestationDstackTimeout = %s, want 20s", cfg.AttestationDstackTimeout)
	}
	if !cfg.AttestationRequireNVIDIAEvidence {
		t.Fatalf("AttestationRequireNVIDIAEvidence = false, want true")
	}
	wantArgs := []string{"--nonce", "{nonce}", "--arch", "HOPPER"}
	if len(cfg.AttestationNVIDIACommandArgs) != len(wantArgs) {
		t.Fatalf("AttestationNVIDIACommandArgs len=%d want %d: %#v", len(cfg.AttestationNVIDIACommandArgs), len(wantArgs), cfg.AttestationNVIDIACommandArgs)
	}
	for i := range wantArgs {
		if cfg.AttestationNVIDIACommandArgs[i] != wantArgs[i] {
			t.Fatalf("AttestationNVIDIACommandArgs[%d]=%q want %q", i, cfg.AttestationNVIDIACommandArgs[i], wantArgs[i])
		}
	}
	if cfg.Upstream != "http://backend:8000" {
		t.Fatalf("Upstream = %q, want http://backend:8000", cfg.Upstream)
	}
}

func TestLoadOpenAIConfigParsesDstackTimeout(t *testing.T) {
	t.Setenv("ATTESTATION_DSTACK_TIMEOUT_SECONDS", "17")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.AttestationDstackTimeout != 17*time.Second {
		t.Fatalf("AttestationDstackTimeout = %s, want 17s", cfg.AttestationDstackTimeout)
	}
}

func TestValidateRejectsNonPositiveDstackTimeout(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	for _, timeout := range []time.Duration{0, -time.Second} {
		cfg.AttestationDstackTimeout = timeout
		if err := Validate(cfg); err == nil {
			t.Fatalf("Validate accepted dstack timeout %s", timeout)
		}
	}
}

func TestLoadOpenAIConfigCanDisableUpstreamErrorClassification(t *testing.T) {
	t.Setenv("UPSTREAM_ERROR_CLASSIFICATION_ENABLED", "false")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.UpstreamErrorClassificationEnabled {
		t.Fatalf("UpstreamErrorClassificationEnabled = true, want false")
	}
}

func TestLoadOpenAIConfigCanDisableRequiredNVIDIAEvidenceForTests(t *testing.T) {
	t.Setenv("ATTESTATION_REQUIRE_NVIDIA_EVIDENCE", "false")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.AttestationRequireNVIDIAEvidence {
		t.Fatalf("AttestationRequireNVIDIAEvidence = true, want false")
	}
}

func TestLoadOpenAIConfigUsesGPUArchInDefaultNVIDIACommandArgs(t *testing.T) {
	t.Setenv("ATTESTATION_GPU_ARCH", "BLACKWELL")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	wantArgs := []string{"--nonce", "{nonce}", "--arch", "BLACKWELL"}
	if len(cfg.AttestationNVIDIACommandArgs) != len(wantArgs) {
		t.Fatalf("AttestationNVIDIACommandArgs len=%d want %d: %#v", len(cfg.AttestationNVIDIACommandArgs), len(wantArgs), cfg.AttestationNVIDIACommandArgs)
	}
	for i := range wantArgs {
		if cfg.AttestationNVIDIACommandArgs[i] != wantArgs[i] {
			t.Fatalf("AttestationNVIDIACommandArgs[%d]=%q want %q", i, cfg.AttestationNVIDIACommandArgs[i], wantArgs[i])
		}
	}
}

func TestLoadOpenAIConfigEnablesAPIAuthWithToken(t *testing.T) {
	t.Setenv("TOKEN", "secret")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if !cfg.APIAuthEnabled {
		t.Fatalf("APIAuthEnabled = false with TOKEN, want true")
	}
}

func TestLoadOpenAIConfigLoadsNVIDIAPayloadURL(t *testing.T) {
	t.Setenv("ATTESTATION_NVIDIA_PAYLOAD_URL", "http://collector:8000/v1/attestation/report")
	t.Setenv("ATTESTATION_NVIDIA_PAYLOAD_AUTHORIZATION", "Bearer secret")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.AttestationNVIDIAPayloadURL != "http://collector:8000/v1/attestation/report" {
		t.Fatalf("AttestationNVIDIAPayloadURL=%q", cfg.AttestationNVIDIAPayloadURL)
	}
	if cfg.AttestationNVIDIAPayloadAuth != "Bearer secret" {
		t.Fatalf("AttestationNVIDIAPayloadAuth=%q", cfg.AttestationNVIDIAPayloadAuth)
	}
}
