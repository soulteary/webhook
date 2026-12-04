package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func TestServiceMetricsRecordExpectedLabels(t *testing.T) {
	fixture := "observability-fixture"
	signature := SignatureMetrics{}
	rate := RateLimitMetrics{}
	trigger := TriggerRuleMetrics{}
	for _, tt := range []struct {
		name    string
		counter prometheus.Counter
		record  func()
	}{
		{"signature success", SignatureVerify.WithLabelValues("success", fixture), func() { signature.RecordSuccess(fixture) }},
		{"signature failure", SignatureVerify.WithLabelValues("failure", fixture), func() { signature.RecordFailure(fixture) }},
		{"signature error", SignatureVerify.WithLabelValues("error", fixture), func() { signature.RecordError(fixture) }},
		{"IP limit", RateLimitHits.WithLabelValues("ip"), rate.RecordIPHit},
		{"user limit", RateLimitHits.WithLabelValues("user"), rate.RecordUserHit},
		{"hook limit", RateLimitHits.WithLabelValues("hook"), rate.RecordHookHit},
		{"global limit", RateLimitHits.WithLabelValues("global"), rate.RecordGlobalHit},
		{"trigger matched", TriggerRules.WithLabelValues(fixture, "matched"), func() { trigger.RecordMatched(fixture) }},
		{"trigger not matched", TriggerRules.WithLabelValues(fixture, "not_matched"), func() { trigger.RecordNotMatched(fixture) }},
		{"trigger error", TriggerRules.WithLabelValues(fixture, "error"), func() { trigger.RecordError(fixture) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := testutil.ToFloat64(tt.counter)
			tt.record()
			require.Equal(t, before+1, testutil.ToFloat64(tt.counter))
		})
	}
}
