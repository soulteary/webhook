package middleware

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSanitizersPreserveAbsentRequestData(t *testing.T) {
	require.Empty(t, SanitizeString(""))
	require.Empty(t, SanitizeJSON(""))
	require.Empty(t, SanitizeQueryString(""))
	require.Empty(t, SanitizeError(""))
	require.Empty(t, SanitizeRequestBody("application/json", nil, true))
	require.Equal(t, "flag&mode=development", SanitizeQueryString("flag&mode=development"))
	require.Equal(t, "partial plain text", SanitizeJSON("partial plain text"))
}
