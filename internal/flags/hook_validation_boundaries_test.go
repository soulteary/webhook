package flags

import (
	"testing"

	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

func TestLoadedHookValidationIdentifiesNestedRuleErrors(t *testing.T) {
	orRule := hook.OrRule{
		{Match: &hook.MatchRule{Type: hook.MatchRegex, Parameter: hook.Argument{Source: hook.SourcePayload, Name: "label"}}},
		{Match: &hook.MatchRule{Type: hook.IPWhitelist, IPRange: "invalid"}},
	}
	notRule := hook.NotRule{Or: &orRule}
	config := hook.Hooks{{ID: "fixture", ExecuteCommand: "echo", TriggerRule: &hook.Rules{Not: &notRule}}}
	err := ValidateLoadedHooks(AppFlags{ValidateStrict: true}, "fixture.yaml", config)
	require.ErrorContains(t, err, "trigger-rule.not.or[0].match.regex")
	require.ErrorContains(t, err, "trigger-rule.not.or[1].match.ip-range")
	require.ErrorContains(t, err, "invalid IP address")
}

func TestLoadedHookValidationIdentifiesMalformedArgumentMetadata(t *testing.T) {
	config := hook.Hooks{{ID: "fixture", ExecuteCommand: "echo",
		JSONStringParameters: []hook.Argument{
			{Source: hook.SourcePayload},
			{Source: hook.SourceString, Name: "label"},
			{Source: "", Name: "label"},
		},
		PassArgumentsToCommand: []hook.Argument{
			{Source: hook.SourceRequest, Name: "method"},
			{Source: hook.SourceRequest, Name: "path"},
		},
	}}
	err := ValidateLoadedHooks(AppFlags{ValidateStrict: true}, "fixture.yaml", config)
	for _, field := range []string{
		"parse-parameters-as-json[0].name",
		"parse-parameters-as-json[1].source",
		"parse-parameters-as-json[2].source",
		"pass-arguments-to-command[1].name",
	} {
		require.ErrorContains(t, err, field)
	}
}
