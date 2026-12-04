package hook

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnsupportedParameterCollectionsReportNodeErrors(t *testing.T) {
	for _, input := range []any{[]string{"value"}, map[string]string{"0": "value"}} {
		_, err := GetParameter("0", input)
		require.True(t, IsParameterNodeError(err), "%v", err)
	}
}

func TestArgumentRetrievalReportsUnsupportedSerialization(t *testing.T) {
	notSerializable := map[string]interface{}{"value": complex(1, 2)}
	fixture := &Request{Payload: notSerializable, Headers: notSerializable, Query: notSerializable}
	for _, source := range []string{SourceEntirePayload, SourceEntireHeaders, SourceEntireQuery} {
		arg := Argument{Source: source}
		value, err := arg.Get(fixture)
		require.ErrorContains(t, err, "unsupported type")
		require.Empty(t, value)
	}
}

func TestFileArgumentsSkipMissingAndMalformedValues(t *testing.T) {
	fixture := &Hook{ID: "fixture", PassFileToCommand: []Argument{
		{Source: SourcePayload, Name: "missing"},
		{Source: SourcePayload, Name: "malformed", Base64Decode: true},
		{Source: SourcePayload, Name: "document", Base64Decode: true},
	}}
	req := &Request{Payload: map[string]interface{}{"malformed": "bad!", "document": "aGVsbG8="}}
	files, errs := fixture.ExtractCommandArgumentsForFile(req)
	require.Equal(t, []FileParameter{{EnvName: EnvNamespace + "DOCUMENT", Data: []byte("hello")}}, files)
	require.Len(t, errs, 2)
	require.ErrorContains(t, errs[0], "missing")
	require.ErrorContains(t, errs[1], "base64 decode error")
}
