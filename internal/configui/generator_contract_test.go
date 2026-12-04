package configui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/invopop/yaml"
	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

func TestGenerateProducesEquivalentHookConfigurationFormats(t *testing.T) {
	handler, err := Handler("/", "http://webhook.example.test", "", "invalid-prefix")
	require.NoError(t, err)
	request := generateRequest{
		ID: "  catalog  ", ExecuteCommand: " fixture-command ", CommandWorkingDirectory: " /fixtures ",
		ResponseMessage: " accepted ", HTTPMethods: " post, GET ", SuccessHTTPResponseCode: http.StatusAccepted,
		IncludeCommandOutputInResponse: true, WebhookBaseURL: "use-default", IncomingPayloadContentType: " application/json ",
		ResponseHeadersJSON:          `[{"name":"X-Service","value":"catalog"}]`,
		PassArgumentsToCommandJSON:   `[{"source":"string","name":"fixed"}]`,
		PassEnvironmentToCommandJSON: `[{"source":"string","name":"fixed","envname":"CATALOG_MODE"}]`,
		TriggerRuleJSON:              `{"match":{"type":"value","value":"catalog","parameter":{"source":"payload","name":"service"}}}`,
	}
	body, err := json.Marshal(request)
	require.NoError(t, err)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var result generateResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Equal(t, "http://webhook.example.test/hooks/catalog", result.CallURL)
	var jsonHooks, yamlHooks hook.Hooks
	require.NoError(t, json.Unmarshal([]byte(result.JSON), &jsonHooks))
	require.NoError(t, yaml.Unmarshal([]byte(result.YAML), &yamlHooks))
	require.Equal(t, jsonHooks, yamlHooks)
	require.Len(t, jsonHooks, 1)
	generated := jsonHooks[0]
	require.Equal(t, "fixture-command", generated.ExecuteCommand)
	require.Equal(t, "/fixtures", generated.CommandWorkingDirectory)
	require.Equal(t, []string{"POST", "GET"}, generated.HTTPMethods)
	require.Equal(t, http.StatusAccepted, generated.SuccessHttpResponseCode)
	require.True(t, generated.CaptureCommandOutput)
	require.Len(t, generated.ResponseHeaders, 1)
	require.Len(t, generated.PassArgumentsToCommand, 1)
	require.Len(t, generated.PassEnvironmentToCommand, 1)
	require.NotNil(t, generated.TriggerRule)
}

func TestGenerateReportsTheInvalidOptionalConfigurationField(t *testing.T) {
	handler, err := Handler("/", "http://webhook.example.test", "", "/hooks")
	require.NoError(t, err)
	for _, field := range []string{"response-headers", "pass-arguments-to-command", "pass-environment-to-command", "trigger-rule"} {
		t.Run(field, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"id": "catalog", "execute-command": "fixture-command", field: "{"})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewReader(body)))
			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Contains(t, response.Body.String(), "invalid "+field+" JSON")
		})
	}
}

func TestLoadPageDataReportsMissingAndMalformedConfiguration(t *testing.T) {
	_, err := loadPageData(fstest.MapFS{}, "config/page.yaml")
	require.Error(t, err)
	files := fstest.MapFS{"config/page.yaml": {Data: []byte("i18n: [malformed\n")}}
	_, err = loadPageData(files, "config/page.yaml")
	require.Error(t, err)
}
