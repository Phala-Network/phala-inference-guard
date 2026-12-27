package server

import (
	"context"
	"fmt"
	"log"
	"strings"

	coreadmission "github.com/Phala-Network/phala-inference-guard/internal/admission"
)

func newDefaultAdmissionService(cfg config) (admissionService, error) {
	return newDefaultAdmissionServiceContext(context.Background(), cfg)
}

func newDefaultAdmissionServiceContext(ctx context.Context, cfg config) (admissionService, error) {
	metricsURL, err := predictiveBackendMetricsURL(cfg)
	if err != nil {
		return nil, err
	}
	startup, err := waitPredictiveBackendStartup(ctx, predictiveBackendStartupProbeConfig{
		MetricsURL:        metricsURL,
		PrefillMetricsURL: cfg.PredictivePrefillMetricsURL,
		StartupTimeout:    cfg.PredictiveStartupProbeTimeout,
		RequestTimeout:    cfg.PredictiveMetricsRequestTimeout,
		RetryInterval:     cfg.PredictiveObservationPollInterval,
	})
	if err != nil {
		return nil, err
	}
	discovery := discoverPredictiveBackend(ctx, cfg, startup, metricsURL)
	runningLimit := discovery.RunningLimit
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	log.Printf(
		"level=info component=tps_controller event=initialized backend_kind=%s model_identity=%s tps_reference=%.6f observation_poll_ms=%d window_concurrency=%d running_limit=%d running_limit_source=%s backend_tier_scheduling=%t warm_prompt_tokens=%d",
		startup.BackendKind,
		startup.ModelIdentitySHA256,
		cfg.PredictiveTPSReference,
		cfg.PredictiveObservationPollInterval.Milliseconds(),
		cfg.PredictiveWindowConcurrency,
		runningLimit.Value,
		runningLimit.Source,
		discovery.BackendTierScheduling,
		discovery.WarmPromptTokens,
	)
	controller, err := coreadmission.NewAdmissionController(coreadmission.ControllerConfig{
		RuntimeIdentity:               startup.ModelIdentitySHA256,
		TPS:                           coreadmission.TPSPolicyConfig{Reference: cfg.PredictiveTPSReference},
		WindowConcurrency:             cfg.PredictiveWindowConcurrency,
		RunningLimit:                  runningLimit.Value,
		RunningLimitSource:            runningLimit.Source,
		PendingFirstByteLeaseDuration: 3 * cfg.PredictiveObservationPollInterval,
		BackendTierScheduling:         discovery.BackendTierScheduling,
		WarmPromptTokens:              discovery.WarmPromptTokens,
	})
	if err != nil {
		return nil, fmt.Errorf("construct admission Controller: %w", err)
	}
	window, ok := controller.StartSampleWindow()
	if !ok {
		controller.Close()
		return nil, fmt.Errorf("initialize admission observation window")
	}
	publication := controller.PublishObservation(window, coreadmission.BackendObservation{
		RuntimeIdentity:       startup.ModelIdentitySHA256,
		ObservedAt:            startup.ObservedAt,
		MaximumAge:            cfg.PredictiveMaximumMetricsAge,
		Running:               int64(startup.Running),
		Waiting:               int64(startup.Waiting),
		GenerationTokensTotal: startup.Generation,
		PreemptionsTotal:      startup.Preemptions,
		RuntimeStartTime:      startup.RuntimeStartTime,
		PrefillTokensTotal:    startup.PrefillCompute,
		PrefillTokensValid:    startup.PrefillComputeValid,
	})
	if !publication.Accepted {
		controller.Close()
		return nil, fmt.Errorf("initialize admission observation: %s", publication.Reason)
	}
	runtime, err := newAdmissionRuntime(
		controller,
		newAdmissionReporter(defaultAdmissionDecisionLogInterval, newAdmissionDecisionLogger(cfg.LogLevel)),
		startup.BackendKind,
		cfg.PredictiveAdmissionMode,
		nil,
	)
	if err != nil {
		controller.Close()
		return nil, err
	}
	observer, err := newAdmissionBackendObserver(admissionBackendObserverConfig{
		BackendKind:       startup.BackendKind,
		MetricsURL:        metricsURL,
		PrefillMetricsURL: cfg.PredictivePrefillMetricsURL,
		RuntimeIdentity:   startup.ModelIdentitySHA256,
		PollInterval:      cfg.PredictiveObservationPollInterval,
		MaximumAge:        cfg.PredictiveMaximumMetricsAge,
		RequestTimeout:    cfg.PredictiveMetricsRequestTimeout,
		Controller:        controller,
	})
	if err != nil {
		_ = runtime.Close()
		return nil, fmt.Errorf("construct admission backend observer: %w", err)
	}
	runtime.observer = observer
	runtime.kvCapacityTokens = startup.KVCapacityTokens
	runtime.warmPromptTokens = discovery.WarmPromptTokens
	runtime.backendTierScheduling = discovery.BackendTierScheduling
	return runtime, nil
}

func predictiveBackendMetricsURL(cfg config) (string, error) {
	metricsURL := strings.TrimSpace(cfg.PredictiveMetricsURL)
	if metricsURL == "" {
		return "", fmt.Errorf("predictive backend metrics URL is empty")
	}
	return metricsURL, nil
}
