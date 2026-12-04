package hook

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidationAllowsOtherFieldsAndReportsInvalidMethods(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hook.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`- id: catalog
  execute-command: fixture-command
  http-methods: [" get ", "Post"]
  extension-field: unused
`), 0o600))
	var hooks Hooks
	require.NoError(t, hooks.LoadFromFileForValidation(file, false))
	require.Len(t, hooks, 1)
	require.Equal(t, []string{"GET", "POST"}, hooks[0].HTTPMethods)
	require.ErrorContains(t, hooks.LoadFromFileStrict(file, false), "extension-field")

	require.NoError(t, os.WriteFile(file, []byte(`- id: catalog
  execute-command: fixture-command
  http-methods: [" post ", "unrecognized"]
`), 0o600))
	require.ErrorContains(t, hooks.LoadFromFileForValidation(file, false), `hook "catalog" has invalid HTTP method "unrecognized"`)
	require.NoError(t, hooks.LoadFromFile(file, false))
	require.Equal(t, []string{"POST"}, hooks[0].HTTPMethods)
}

func TestRequiredTemplateEnvironmentVariableIsReported(t *testing.T) {
	const varName = "WEBHOOK_TEST_CONFIG_REQUIRED_PATH"
	file := filepath.Join(t.TempDir(), "hook.yaml")
	body := `- id: catalog
  execute-command: '{{ getenvRequired "WEBHOOK_TEST_CONFIG_REQUIRED_PATH" }}'
`
	require.NoError(t, os.WriteFile(file, []byte(body), 0o600))
	var hooks Hooks
	t.Setenv(varName, "   ")
	require.ErrorContains(t, hooks.LoadFromFile(file, true), "required environment variable "+varName+" is empty")
	t.Setenv(varName, "fixture-command")
	require.NoError(t, hooks.LoadFromFile(file, true))
	require.Len(t, hooks, 1)
	require.Equal(t, "fixture-command", hooks[0].ExecuteCommand)
}

func TestExtractCommaSeparatedValuesPreservesOrderAndRepeatedKeys(t *testing.T) {
	require.Equal(t, []string{"first", "second", ""}, ExtractCommaSeparatedValues(" selected=first , ignored=value, selected=second, selected= ", "selected="))
	require.Empty(t, ExtractCommaSeparatedValues("missing=fixture", "selected="))
}
