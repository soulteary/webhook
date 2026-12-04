package configui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSaveInfersYAMLAndReportsOrdinaryContentErrors(t *testing.T) {
	dir := t.TempDir()
	const token = "fixture-save-token"
	valid := "- id: fixture\n  execute-command: echo\n"
	validJSON := `[{"id":"fixture","execute-command":"echo"}]`
	for _, tc := range []struct {
		name, filename, format, content, message string
		status                                   int
	}{
		{"default YAML", "valid.yml", "", valid, "valid.yml", http.StatusOK},
		{"default JSON", "valid.json", "", validJSON, "valid.json", http.StatusOK},
		{"JSON filename mismatch", "wrong.yml", "json", validJSON, "json format requires", http.StatusBadRequest},
		{"missing filename", " ", "", valid, "filename is required", http.StatusBadRequest},
		{"missing content", "empty.yaml", "yaml", " ", "content is required", http.StatusBadRequest},
		{"unknown format", "invalid.yaml", "toml", valid, "format must be json or yaml", http.StatusBadRequest},
		{"wrong extension", "invalid.json", "yaml", valid, "yaml format requires", http.StatusBadRequest},
		{"broken YAML", "invalid.yaml", "yaml", "[invalid", "invalid hook yaml", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(saveRequest{Filename: tc.filename, Format: tc.format, Content: tc.content})
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodPost, "/api/save", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(SaveTokenHeader, token)
			response := httptest.NewRecorder()
			runSave(response, req, dir, token)
			require.Equal(t, tc.status, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), tc.message)
		})
	}
	request := httptest.NewRequest(http.MethodPost, "/api/save", bytes.NewBufferString(`{`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(SaveTokenHeader, token)
	recorder := httptest.NewRecorder()
	runSave(recorder, request, dir, token)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "invalid json")

	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 2)
	for name, content := range map[string]string{"valid.yml": valid, "valid.json": validJSON} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.Equal(t, content, string(data))
	}
}
