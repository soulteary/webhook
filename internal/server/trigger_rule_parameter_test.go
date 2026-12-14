package server

import (
	"net/http/httptest"
	"testing"

	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvaluateTriggerRulesFailsClosedWhenNegatedParameterIsMissing(t *testing.T) {
	matchMissingRef := func() *hook.MatchRule {
		return &hook.MatchRule{
			Type:      "value",
			Value:     "refs/heads/development",
			Parameter: hook.Argument{Source: "payload", Name: "ref"},
		}
	}

	tests := []struct {
		name    string
		rule    *hook.Rules
		payload map[string]interface{}
		want    bool
	}{
		{
			name:    "not of match",
			rule:    &hook.Rules{Not: &hook.NotRule{Match: matchMissingRef()}},
			payload: map[string]interface{}{},
			want:    false,
		},
		{
			name:    "not of and",
			rule:    &hook.Rules{Not: &hook.NotRule{And: &hook.AndRule{{Match: matchMissingRef()}}}},
			payload: map[string]interface{}{},
			want:    false,
		},
		{
			name:    "not of or",
			rule:    &hook.Rules{Not: &hook.NotRule{Or: &hook.OrRule{{Match: matchMissingRef()}}}},
			payload: map[string]interface{}{},
			want:    false,
		},
		{
			name:    "or containing not",
			rule:    &hook.Rules{Or: &hook.OrRule{{Not: &hook.NotRule{Match: matchMissingRef()}}}},
			payload: map[string]interface{}{},
			want:    false,
		},
		{
			name:    "and containing not",
			rule:    &hook.Rules{And: &hook.AndRule{{Not: &hook.NotRule{Match: matchMissingRef()}}}},
			payload: map[string]interface{}{},
			want:    false,
		},
		{
			name:    "not of match with an allowed value",
			rule:    &hook.Rules{Not: &hook.NotRule{Match: matchMissingRef()}},
			payload: map[string]interface{}{"ref": "refs/heads/main"},
			want:    true,
		},
		{
			name:    "not of match with the excluded value",
			rule:    &hook.Rules{Not: &hook.NotRule{Match: matchMissingRef()}},
			payload: map[string]interface{}{"ref": "refs/heads/development"},
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &hook.Hook{ID: "test-hook", TriggerRule: tt.rule}
			req := &hook.Request{ID: "test-request", Payload: tt.payload}

			ok, err := evaluateTriggerRules(httptest.NewRecorder(), h, req, "test-request", "test-hook")
			require.NoError(t, err)
			assert.Equal(t, tt.want, ok)
		})
	}
}
