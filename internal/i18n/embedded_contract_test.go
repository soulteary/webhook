package i18n

import (
	"testing"
	"testing/fstest"

	i18nkit "github.com/soulteary/i18n-kit/v4"
	"github.com/stretchr/testify/require"
)

func TestEmbeddedLocalesLoadSupportedFilesAndSkipInvalidEntries(t *testing.T) {
	bundle := i18nkit.NewBundle(i18nkit.LangEN)
	files := fstest.MapFS{
		"locales/en-US.yaml":     {Data: []byte("WELCOME: hello\n")},
		"locales/zh-CN.json":     {Data: []byte(`{"WELCOME":"你好"}`)},
		"locales/es-ES.yml":      {Data: []byte("WELCOME: [unclosed\n")},
		"locales/fr-FR.json":     {Data: []byte(`{"WELCOME":`)},
		"locales/unknown.json":   {Data: []byte(`{"WELCOME":"ignored"}`)},
		"locales/en-US.txt":      {Data: []byte("WELCOME: ignored\n")},
		"locales/de-DE.yaml/ext": {Data: []byte("not a locale file\n")},
	}
	require.NoError(t, loadEmbeddedLocales(bundle, files))
	require.Equal(t, "hello", bundle.GetTranslation(i18nkit.LangEN, "WELCOME"))
	for _, tt := range []struct{ locale, want string }{
		{"zh-CN", "你好"},
		{"es-ES", "hello"},
		{"fr-FR", "hello"},
	} {
		lang, ok := i18nkit.ParseLanguage(tt.locale)
		require.True(t, ok, tt.locale)
		require.Equal(t, tt.want, bundle.GetTranslation(lang, "WELCOME"), tt.locale)
	}
}

func TestMessageFallsBackBeforeLocaleIsInitialized(t *testing.T) {
	previous := GLOBAL_BUNDLE
	GLOBAL_BUNDLE = nil
	t.Cleanup(func() { GLOBAL_BUNDLE = previous })
	require.Equal(t, "test-key", GetMessage("test-key"))
}
