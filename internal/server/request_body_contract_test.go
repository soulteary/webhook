package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"github.com/soulteary/webhook/internal/flags"
	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

func TestMultipartBodyPreservesRepeatedValuesAndJSONUploads(t *testing.T) {
	var body bytes.Buffer
	builder := multipart.NewWriter(&body)
	for _, label := range []string{"first", "second"} {
		require.NoError(t, builder.WriteField("label", label))
	}
	for _, content := range []string{`{"sequence":1}`, "invalid JSON", `{"sequence":2}`} {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="catalog"; filename="catalog.json"`)
		header.Set("Content-Type", "application/json")
		part, err := builder.CreatePart(header)
		require.NoError(t, err)
		_, err = io.WriteString(part, content)
		require.NoError(t, err)
	}
	require.NoError(t, builder.Close())
	request := httptest.NewRequest(http.MethodPost, "/hooks/catalog", bytes.NewReader(body.Bytes()))
	request.Header.Set("Content-Type", builder.FormDataContentType())
	writer := httptest.NewRecorder()
	var parsed hook.Request
	require.NoError(t, parseRequestBody(writer, request, &parsed, &hook.Hook{}, flags.AppFlags{MaxMultipartMem: 1024}, "req", "catalog"))
	t.Cleanup(func() { require.NoError(t, request.MultipartForm.RemoveAll()) })
	require.Equal(t, body.Bytes(), parsed.Body)
	require.Equal(t, []string{"first", "second"}, parsed.Payload["label"])
	require.Equal(t, []any{map[string]any{"sequence": json.Number("1")}, map[string]any{"sequence": json.Number("2")}}, parsed.Payload["catalog"])
}

func TestParseRequestBodyReportsReadAndMultipartErrors(t *testing.T) {
	for _, tt := range []struct {
		name, contentType string
		body              io.Reader
		maxBytes          int64
		wantStatus        int
		wantMessage       string
	}{
		{"read error", "application/json", &errorReader{}, 1024, http.StatusBadRequest, "Error reading request body"},
		{"body limit", "application/json", strings.NewReader(`{"label":"first"}`), 3, http.StatusRequestEntityTooLarge, "maximum size is 3 bytes"},
		{"multipart limit", "multipart/form-data; boundary=fixture", strings.NewReader("--fixture\r\n"), 3, http.StatusRequestEntityTooLarge, "maximum size is 3 bytes"},
		{"multipart incomplete", "multipart/form-data; boundary=fixture", strings.NewReader("--fixture\r\nContent-Disposition: form-data; name=\"catalog\"\r\n\r\npartial"), 1024, http.StatusBadRequest, "Error occurred while parsing multipart form"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/hooks/catalog", tt.body)
			request.Header.Set("Content-Type", tt.contentType)
			writer := httptest.NewRecorder()
			var parsed hook.Request
			require.Error(t, parseRequestBody(writer, request, &parsed, &hook.Hook{}, flags.AppFlags{MaxRequestBodySize: tt.maxBytes}, "req", "catalog"))
			require.Equal(t, tt.wantStatus, writer.Code)
			require.Contains(t, writer.Body.String(), tt.wantMessage)
		})
	}
}
