package pigconfig

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

func Validate(cfg Config) error {
	if cfg.Listen == "" {
		return fmt.Errorf("LISTEN must not be empty")
	}
	if err := validateHTTPURL("UPSTREAM", cfg.Upstream); err != nil {
		return err
	}
	if err := validateBackendReadinessPath(cfg.BackendReadinessPath); err != nil {
		return err
	}
	if cfg.BackendReadinessTimeout != 0 &&
		(cfg.BackendReadinessTimeout < time.Second || cfg.BackendReadinessTimeout > 5*time.Second) {
		return fmt.Errorf("BACKEND_READINESS_TIMEOUT_SECONDS must be in [1, 5]")
	}
	if err := validateHTTPURL("PREDICTIVE_METRICS_URL", cfg.PredictiveMetricsURL); err != nil {
		return err
	}
	if endpoint := cfg.PredictivePrefillMetricsURL; endpoint != "" {
		if err := validateHTTPURL("PREDICTIVE_PREFILL_METRICS_URL", endpoint); err != nil {
			return err
		}
		if endpoint == cfg.PredictiveMetricsURL || cfg.PredictiveRunningLimit <= 0 {
			return fmt.Errorf("PREDICTIVE_PREFILL_METRICS_URL requires distinct decode metrics and a positive PREDICTIVE_RUNNING_LIMIT")
		}
	}
	if cfg.APIAuthEnabled && cfg.Token == "" {
		return fmt.Errorf("API_AUTH_ENABLED requires TOKEN")
	}
	if cfg.ProxyTimeout <= 0 {
		return fmt.Errorf("PROXY_TIMEOUT_SECONDS must be > 0")
	}
	if cfg.HTTPBodyReadTimeout <= 0 || cfg.HTTPBodyReadTimeout > 24*time.Hour ||
		cfg.HTTPWriteIdleTimeout <= 0 || cfg.HTTPWriteIdleTimeout > 24*time.Hour ||
		cfg.HTTPIdleTimeout <= 0 || cfg.HTTPIdleTimeout > 24*time.Hour {
		return fmt.Errorf("HTTP read, write-idle and idle timeouts must be positive and at most 24 hours")
	}
	if cfg.StatusLogInterval < 0 {
		return fmt.Errorf("PIG_STATUS_LOG_INTERVAL_SECONDS must be >= 0")
	}
	if cfg.LogLevel != "info" && cfg.LogLevel != "debug" {
		return fmt.Errorf("PIG_LOG_LEVEL must be info or debug")
	}
	if cfg.AttestationEnabled && cfg.AttestationNVIDIACommandTimeout <= 0 {
		return fmt.Errorf("ATTESTATION_NVIDIA_COMMAND_TIMEOUT_SECONDS must be > 0 when ATTESTATION_ENABLED=true")
	}
	if cfg.AttestationEnabled && cfg.AttestationDstackTimeout <= 0 {
		return fmt.Errorf("ATTESTATION_DSTACK_TIMEOUT_SECONDS must be > 0 when ATTESTATION_ENABLED=true")
	}
	return validatePredictiveAdmissionConfig(cfg)
}

func validateBackendReadinessPath(path string) error {
	if path != "" && path != "/ready" && path != "/health" {
		return fmt.Errorf("BACKEND_READINESS_PATH must be empty, /ready or /health")
	}
	return nil
}

func validatePredictiveAdmissionConfig(cfg Config) error {
	if cfg.PredictiveAdmissionMode != "shadow" && cfg.PredictiveAdmissionMode != "enforce" {
		return fmt.Errorf("PREDICTIVE_ADMISSION_MODE must be shadow or enforce")
	}
	if cfg.PredictiveScannerBodyBytes <= 0 || cfg.PredictiveScannerConcurrency <= 0 {
		return fmt.Errorf("predictive scanner bounds must be positive")
	}
	if cfg.PredictiveStartupProbeTimeout <= 0 || cfg.PredictiveStartupProbeTimeout > predictiveMaximumStartupProbeTimeout ||
		cfg.PredictiveMetricsRequestTimeout <= 0 || cfg.PredictiveMetricsRequestTimeout > predictiveMaximumMetricsRequestTime ||
		cfg.PredictiveMetricsRequestTimeout > cfg.PredictiveStartupProbeTimeout {
		return fmt.Errorf("predictive startup and metrics request timeouts are invalid")
	}
	if cfg.PredictiveObservationPollInterval <= 0 || cfg.PredictiveObservationPollInterval > predictiveMaximumMetricsRequestTime ||
		cfg.PredictiveMaximumMetricsAge < cfg.PredictiveObservationPollInterval || cfg.PredictiveMaximumMetricsAge > predictiveMaximumMetricsRequestTime {
		return fmt.Errorf("predictive metrics freshness bounds are invalid")
	}
	if !finite(cfg.PredictiveTPSReference) || cfg.PredictiveTPSReference < 0 || cfg.PredictiveTPSReference > 1_000_000 {
		return fmt.Errorf("PREDICTIVE_TPS_REFERENCE must be finite and in [0, 1000000]")
	}
	if cfg.PredictiveWindowConcurrency <= 0 || cfg.PredictiveWindowConcurrency > maximumPredictiveSequenceBound {
		return fmt.Errorf("PREDICTIVE_WINDOW_CONCURRENCY must be in [1, %d]", maximumPredictiveSequenceBound)
	}
	if cfg.PredictiveRunningLimit < 0 || cfg.PredictiveRunningLimit > maximumPredictiveSequenceBound {
		return fmt.Errorf("PREDICTIVE_RUNNING_LIMIT must be in [0, %d]", maximumPredictiveSequenceBound)
	}
	return nil
}

func validateHTTPURL(name, value string) error {
	if strings.Contains(value, ",") {
		return fmt.Errorf("%s must be exactly one absolute HTTP URL", name)
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("%s must be one absolute HTTP URL without query or fragment", name)
	}
	return nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
