package flags

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/soulteary/cli-kit/configutil"
	"github.com/soulteary/cli-kit/env"
	"github.com/soulteary/webhook/internal/hook"
	"github.com/soulteary/webhook/internal/hooksdir"
	"github.com/soulteary/webhook/internal/rules"
)

// ParseConfig parses configuration from CLI flags and environment variables.
// Priority: CLI flag > Environment variable > Default value
func ParseConfig() AppFlags {
	return ParseArgs(os.Args[1:])
}

// ParseArgs resolves an explicit list of arguments using the same environment defaults.
func ParseArgs(args []string) AppFlags {
	fs := flag.NewFlagSet("webhook", flag.ExitOnError)

	// Define all flags
	fs.String("profile", DEFAULT_PROFILE, "configuration profile: compat preserves historical defaults; secure enables production-safe defaults")
	fs.String("ip", DEFAULT_HOST, "ip the webhook should serve hooks on")
	fs.Int("port", DEFAULT_PORT, "port the webhook should serve hooks on")
	fs.Bool("verbose", DEFAULT_ENABLE_VERBOSE, "show verbose output")
	fs.String("logfile", DEFAULT_LOG_PATH, "send log output to a file; implicitly enables verbose logging")
	fs.Bool("debug", DEFAULT_ENABLE_DEBUG, "show debug output")
	fs.Bool("nopanic", DEFAULT_ENABLE_NO_PANIC, "do not panic if hooks cannot be loaded when webhook is not running in verbose mode")
	fs.Bool("hotreload", DEFAULT_ENABLE_HOT_RELOAD, "watch hooks file for changes and reload them automatically")
	fs.String("urlprefix", DEFAULT_URL_PREFIX, "url prefix to use for served hooks (protocol://yourserver:port/PREFIX/:hook-id)")
	fs.Bool("template", DEFAULT_ENABLE_PARSE_TEMPLATE, "parse hooks file as a Go template")
	fs.Bool("x-request-id", DEFAULT_ENABLE_X_REQUEST_ID, "use X-Request-Id header, if present, as request ID")
	fs.Int("x-request-id-limit", DEFAULT_X_REQUEST_ID_LIMIT, "truncate X-Request-Id header to limit; default no limit")
	fs.Int64("max-multipart-mem", DEFAULT_MAX_MPART_MEM, "maximum memory in bytes for parsing multipart form data before disk caching")
	fs.Int64("max-request-body-size", DEFAULT_MAX_REQUEST_BODY_SIZE, "maximum size in bytes for request body (default 10MB)")
	fs.Int("setgid", DEFAULT_GID, "set group ID after opening listening port; must be used with setuid")
	fs.Int("setuid", DEFAULT_UID, "set user ID after opening listening port; must be used with setgid")
	fs.String("http-methods", DEFAULT_HTTP_METHODS, `set default allowed HTTP methods (ie. "POST"); separate methods with comma`)
	fs.String("pidfile", DEFAULT_PID_FILE, "create PID file at the given path")

	fs.String("lang", DEFAULT_LANG, "set the language code for the webhook")
	fs.String("lang-dir", DEFAULT_I18N_DIR, "set the directory for the i18n files")

	fs.Int("hook-timeout-seconds", DEFAULT_HOOK_TIMEOUT_SECONDS, "default timeout in seconds for hook execution (default 30)")
	fs.Int("max-concurrent-hooks", DEFAULT_MAX_CONCURRENT_HOOKS, "maximum number of concurrent hook executions (default 10)")
	fs.Int("hook-execution-timeout", DEFAULT_HOOK_EXECUTION_TIMEOUT, "timeout in seconds for acquiring execution slot when max concurrent hooks reached (default 5)")
	fs.Bool("allow-auto-chmod", DEFAULT_ALLOW_AUTO_CHMOD, "allow automatically modifying file permissions when permission denied (SECURITY RISK: default false)")

	// Security flags
	fs.String("allowed-command-paths", DEFAULT_ALLOWED_COMMAND_PATHS, "comma-separated list of allowed command paths (directories or files) for command execution whitelist; empty means no whitelist check")
	fs.Int("max-arg-length", DEFAULT_MAX_ARG_LENGTH, "maximum length for a single command argument in bytes (default 1MB)")
	fs.Int("max-total-args-length", DEFAULT_MAX_TOTAL_ARGS_LENGTH, "maximum total length for all command arguments in bytes (default 10MB)")
	fs.Int("max-args-count", DEFAULT_MAX_ARGS_COUNT, "maximum number of command arguments (default 1000)")
	fs.Bool("strict-mode", DEFAULT_STRICT_MODE, "strict mode: reject arguments containing potentially dangerous characters (default false)")

	// Rate limiting flags
	fs.Bool("rate-limit-enabled", DEFAULT_RATE_LIMIT_ENABLED, "enable rate limiting (default false)")
	fs.Int("rate-limit-rps", DEFAULT_RATE_LIMIT_RPS, "rate limit requests per second (default 100)")
	fs.Int("rate-limit-burst", DEFAULT_RATE_LIMIT_BURST, "rate limit burst size (default 10)")
	fs.Int("rate-limit-per-ip-rps", 0, "per-client-IP rate limit in requests per second; 0 uses rate-limit-rps (set lower than the global limit so one client cannot exhaust it)")
	fs.Int("rate-limit-per-ip-burst", 0, "per-client-IP burst size; 0 uses rate-limit-burst")
	fs.String("trusted-proxies", "", "comma separated IPs/CIDRs of trusted reverse proxies; X-Forwarded-For / X-Real-IP are only honored for rate limiting when the request comes from one of them (default empty: use the TCP peer address)")

	// Redis rate limiting flags (分布式限流)
	fs.Bool("redis-enabled", DEFAULT_REDIS_ENABLED, "enable Redis for distributed rate limiting (default false)")
	fs.String("redis-addr", DEFAULT_REDIS_ADDR, "Redis server address (default localhost:6379)")
	fs.String("redis-password", DEFAULT_REDIS_PASSWORD, "Redis password (default empty)")
	fs.Int("redis-db", DEFAULT_REDIS_DB, "Redis database index (default 0)")
	fs.String("redis-key-prefix", DEFAULT_REDIS_KEY_PREFIX, "Redis key prefix for rate limiting (default webhook:ratelimit:)")
	fs.Int("rate-limit-window", DEFAULT_RATE_LIMIT_WINDOW, "rate limit window in seconds (default 60)")

	// Logging flags
	fs.Bool("log-request-body", DEFAULT_LOG_REQUEST_BODY, "log request body in debug mode (default false, SECURITY: may expose sensitive data)")

	// HTTP server timeout flags
	fs.Int("read-header-timeout-seconds", DEFAULT_READ_HEADER_TIMEOUT_SECONDS, "timeout in seconds for reading request headers (default 5)")
	fs.Int("read-timeout-seconds", DEFAULT_READ_TIMEOUT_SECONDS, "timeout in seconds for reading request body (default 10)")
	fs.Int("write-timeout-seconds", DEFAULT_WRITE_TIMEOUT_SECONDS, "timeout in seconds for writing response (default 30)")
	fs.Int("idle-timeout-seconds", DEFAULT_IDLE_TIMEOUT_SECONDS, "timeout in seconds for idle connections (default 90)")
	fs.Int("max-header-bytes", DEFAULT_MAX_HEADER_BYTES, "maximum size in bytes for request headers (default 1MB)")

	// Tracing flags
	fs.Bool("tracing-enabled", DEFAULT_TRACING_ENABLED, "enable distributed tracing with OpenTelemetry (default false)")
	fs.String("otlp-endpoint", DEFAULT_OTLP_ENDPOINT, "OTLP exporter endpoint (e.g., localhost:4318)")
	fs.String("tracing-service-name", DEFAULT_TRACING_SVC_NAME, "service name for tracing (default 'webhook')")

	// Audit flags
	fs.Bool("audit-enabled", DEFAULT_AUDIT_ENABLED, "enable audit logging (default false)")
	fs.String("audit-storage-type", DEFAULT_AUDIT_STORAGE_TYPE, "audit storage type: file, redis, or database (default 'file')")
	fs.String("audit-file-path", DEFAULT_AUDIT_FILE_PATH, "audit log file path when storage type is file (default './audit.log')")
	fs.Int("audit-queue-size", DEFAULT_AUDIT_QUEUE_SIZE, "audit async write queue size (default 1000)")
	fs.Int("audit-workers", DEFAULT_AUDIT_WORKERS, "number of audit async write workers (default 2)")
	fs.Bool("audit-mask-ip", DEFAULT_AUDIT_MASK_IP, "mask IP addresses in audit logs (default true)")

	// OpenAPI flags (recommend only for debugging or intranet)
	fs.Bool("openapi", DEFAULT_OPENAPI_ENABLED, "enable OpenAPI spec: serve at openapi-path and/or print to stdout; recommend only for debugging or intranet (default false)")
	fs.String("openapi-path", DEFAULT_OPENAPI_PATH, "HTTP path for OpenAPI spec when openapi is enabled (default /openapi)")
	fs.Bool("openapi-print", DEFAULT_OPENAPI_PRINT, "print OpenAPI spec to stdout at startup when openapi is enabled (default false)")

	// Config UI flags (config generator Web UI)
	fs.Bool("config-ui", DEFAULT_CONFIG_UI_ENABLED, "enable config generator Web UI at config-ui-path (default false)")
	fs.String("config-ui-path", DEFAULT_CONFIG_UI_PATH, "HTTP path for config UI when config-ui is enabled (default /config-ui)")
	fs.String("config-ui-token", "", "token required (X-Config-UI-Token header) by the config UI save API; when empty the save API is disabled (prefer the CONFIG_UI_TOKEN env var)")

	// Hooks directory: scan for *.json, *.yaml; when empty, watch for new files (use with or without -hotreload)
	fs.String("hooks-dir", DEFAULT_HOOKS_DIR, "directory to scan for hook config files (*.json, *.yaml); if empty, watch for new files")

	showVersion := fs.Bool("version", false, "display webhook version and quit")
	validateConfig := fs.Bool("validate-config", false, "validate configuration and exit")
	validateStrict := fs.Bool("validate-strict", false, "reject unknown fields while validating hook files")
	doctor := fs.Bool("doctor", false, "check configuration, hook commands, and working directories, then exit")

	// Multi-value flags
	rules.RLockHooksFiles()
	hooksFiles := make(hook.HooksFiles, len(rules.HooksFiles))
	copy(hooksFiles, rules.HooksFiles)
	rules.RUnlockHooksFiles()
	fs.Var(&hooksFiles, "hooks", "path to the json file containing defined hooks the webhook should serve, use multiple times to load from different files")

	var responseHeaders hook.ResponseHeaders
	fs.Var(&responseHeaders, "header", "response header to return, specified in format name=value, use multiple times to set multiple headers")

	// Parse command line arguments
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing flags: %v\n", err)
		os.Exit(1)
	}

	// Track explicitly set flags so we can distinguish defaults from user intent.
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	// Build config using configutil with priority: CLI > ENV > Default
	var flags AppFlags

	// Basic settings
	flags.Profile = strings.ToLower(strings.TrimSpace(configutil.ResolveString(fs, "profile", ENV_KEY_PROFILE, DEFAULT_PROFILE, true)))
	flags.Host = configutil.ResolveString(fs, "ip", ENV_KEY_HOST, DEFAULT_HOST, true)
	flags.Port = configutil.ResolveInt(fs, "port", ENV_KEY_PORT, DEFAULT_PORT, false)
	flags.Verbose = configutil.ResolveBool(fs, "verbose", ENV_KEY_VERBOSE, DEFAULT_ENABLE_VERBOSE)
	flags.LogPath = configutil.ResolveString(fs, "logfile", ENV_KEY_LOG_PATH, DEFAULT_LOG_PATH, true)
	flags.Debug = configutil.ResolveBool(fs, "debug", ENV_KEY_DEBUG, DEFAULT_ENABLE_DEBUG)
	flags.NoPanic = configutil.ResolveBool(fs, "nopanic", ENV_KEY_NO_PANIC, DEFAULT_ENABLE_NO_PANIC)
	flags.HotReload = configutil.ResolveBool(fs, "hotreload", ENV_KEY_HOT_RELOAD, DEFAULT_ENABLE_HOT_RELOAD)
	flags.HooksURLPrefix = configutil.ResolveString(fs, "urlprefix", ENV_KEY_HOOKS_URLPREFIX, DEFAULT_URL_PREFIX, true)
	flags.AsTemplate = configutil.ResolveBool(fs, "template", ENV_KEY_TEMPLATE, DEFAULT_ENABLE_PARSE_TEMPLATE)
	flags.UseXRequestID = configutil.ResolveBool(fs, "x-request-id", ENV_KEY_X_REQUEST_ID, DEFAULT_ENABLE_X_REQUEST_ID)
	flags.XRequestIDLimit = configutil.ResolveInt(fs, "x-request-id-limit", ENV_KEY_X_REQUEST_ID, DEFAULT_X_REQUEST_ID_LIMIT, true)
	flags.MaxMultipartMem = configutil.ResolveInt64(fs, "max-multipart-mem", ENV_KEY_MAX_MPART_MEM, int64(DEFAULT_MAX_MPART_MEM), true)
	flags.MaxRequestBodySize = configutil.ResolveInt64(fs, "max-request-body-size", ENV_KEY_MAX_REQUEST_BODY_SIZE, int64(DEFAULT_MAX_REQUEST_BODY_SIZE), true)
	flags.SetGID = configutil.ResolveInt(fs, "setgid", ENV_KEY_GID, DEFAULT_GID, true)
	flags.SetUID = configutil.ResolveInt(fs, "setuid", ENV_KEY_UID, DEFAULT_UID, true)
	flags.HttpMethods = configutil.ResolveString(fs, "http-methods", ENV_KEY_HTTP_METHODS, DEFAULT_HTTP_METHODS, true)
	flags.PidPath = configutil.ResolveString(fs, "pidfile", ENV_KEY_PID_FILE, DEFAULT_PID_FILE, true)

	// i18n settings
	flags.Lang = configutil.ResolveString(fs, "lang", ENV_KEY_LANG, DEFAULT_LANG, true)
	flags.I18nDir = configutil.ResolveString(fs, "lang-dir", ENV_KEY_I18N, DEFAULT_I18N_DIR, true)

	// Hook execution configuration
	flags.HookTimeoutSeconds = configutil.ResolveInt(fs, "hook-timeout-seconds", ENV_KEY_HOOK_TIMEOUT_SECONDS, DEFAULT_HOOK_TIMEOUT_SECONDS, true)
	flags.MaxConcurrentHooks = configutil.ResolveInt(fs, "max-concurrent-hooks", ENV_KEY_MAX_CONCURRENT_HOOKS, DEFAULT_MAX_CONCURRENT_HOOKS, false)
	flags.HookExecutionTimeout = configutil.ResolveInt(fs, "hook-execution-timeout", ENV_KEY_HOOK_EXECUTION_TIMEOUT, DEFAULT_HOOK_EXECUTION_TIMEOUT, true)
	flags.AllowAutoChmod = configutil.ResolveBool(fs, "allow-auto-chmod", ENV_KEY_ALLOW_AUTO_CHMOD, DEFAULT_ALLOW_AUTO_CHMOD)

	// Security settings
	flags.AllowedCommandPaths = configutil.ResolveString(fs, "allowed-command-paths", ENV_KEY_ALLOWED_COMMAND_PATHS, DEFAULT_ALLOWED_COMMAND_PATHS, true)
	flags.MaxArgLength = configutil.ResolveInt(fs, "max-arg-length", ENV_KEY_MAX_ARG_LENGTH, DEFAULT_MAX_ARG_LENGTH, false)
	flags.MaxTotalArgsLength = configutil.ResolveInt(fs, "max-total-args-length", ENV_KEY_MAX_TOTAL_ARGS_LENGTH, DEFAULT_MAX_TOTAL_ARGS_LENGTH, false)
	flags.MaxArgsCount = configutil.ResolveInt(fs, "max-args-count", ENV_KEY_MAX_ARGS_COUNT, DEFAULT_MAX_ARGS_COUNT, false)
	flags.StrictMode = configutil.ResolveBool(fs, "strict-mode", ENV_KEY_STRICT_MODE, DEFAULT_STRICT_MODE)

	// Rate limiting settings
	flags.RateLimitEnabled = configutil.ResolveBool(fs, "rate-limit-enabled", ENV_KEY_RATE_LIMIT_ENABLED, DEFAULT_RATE_LIMIT_ENABLED)
	flags.RateLimitRPS = configutil.ResolveInt(fs, "rate-limit-rps", ENV_KEY_RATE_LIMIT_RPS, DEFAULT_RATE_LIMIT_RPS, false)
	flags.RateLimitBurst = configutil.ResolveInt(fs, "rate-limit-burst", ENV_KEY_RATE_LIMIT_BURST, DEFAULT_RATE_LIMIT_BURST, false)
	flags.RateLimitPerIPRPS = configutil.ResolveInt(fs, "rate-limit-per-ip-rps", ENV_KEY_RATE_LIMIT_PER_IP_RPS, 0, true)
	flags.RateLimitPerIPBurst = configutil.ResolveInt(fs, "rate-limit-per-ip-burst", ENV_KEY_RATE_LIMIT_PER_IP_BURST, 0, true)
	flags.TrustedProxies = configutil.ResolveString(fs, "trusted-proxies", ENV_KEY_TRUSTED_PROXIES, "", true)

	// Redis rate limiting settings (分布式限流)
	flags.RedisEnabled = configutil.ResolveBool(fs, "redis-enabled", ENV_KEY_REDIS_ENABLED, DEFAULT_REDIS_ENABLED)
	flags.RedisAddr = configutil.ResolveString(fs, "redis-addr", ENV_KEY_REDIS_ADDR, DEFAULT_REDIS_ADDR, true)
	flags.RedisPassword = configutil.ResolveString(fs, "redis-password", ENV_KEY_REDIS_PASSWORD, DEFAULT_REDIS_PASSWORD, true)
	flags.RedisDB = configutil.ResolveInt(fs, "redis-db", ENV_KEY_REDIS_DB, DEFAULT_REDIS_DB, true)
	flags.RedisKeyPrefix = configutil.ResolveString(fs, "redis-key-prefix", ENV_KEY_REDIS_KEY_PREFIX, DEFAULT_REDIS_KEY_PREFIX, true)
	flags.RateLimitWindowSec = configutil.ResolveInt(fs, "rate-limit-window", ENV_KEY_RATE_LIMIT_WINDOW, DEFAULT_RATE_LIMIT_WINDOW, true)

	// Logging settings
	flags.LogRequestBody = configutil.ResolveBool(fs, "log-request-body", ENV_KEY_LOG_REQUEST_BODY, DEFAULT_LOG_REQUEST_BODY)

	// HTTP server timeout settings
	flags.ReadHeaderTimeoutSeconds = configutil.ResolveInt(fs, "read-header-timeout-seconds", ENV_KEY_READ_HEADER_TIMEOUT_SECONDS, DEFAULT_READ_HEADER_TIMEOUT_SECONDS, true)
	flags.ReadTimeoutSeconds = configutil.ResolveInt(fs, "read-timeout-seconds", ENV_KEY_READ_TIMEOUT_SECONDS, DEFAULT_READ_TIMEOUT_SECONDS, true)
	flags.WriteTimeoutSeconds = configutil.ResolveInt(fs, "write-timeout-seconds", ENV_KEY_WRITE_TIMEOUT_SECONDS, DEFAULT_WRITE_TIMEOUT_SECONDS, true)
	flags.IdleTimeoutSeconds = configutil.ResolveInt(fs, "idle-timeout-seconds", ENV_KEY_IDLE_TIMEOUT_SECONDS, DEFAULT_IDLE_TIMEOUT_SECONDS, true)
	flags.MaxHeaderBytes = configutil.ResolveInt(fs, "max-header-bytes", ENV_KEY_MAX_HEADER_BYTES, DEFAULT_MAX_HEADER_BYTES, false)

	// Tracing settings
	flags.TracingEnabled = configutil.ResolveBool(fs, "tracing-enabled", ENV_KEY_TRACING_ENABLED, DEFAULT_TRACING_ENABLED)
	flags.OTLPEndpoint = configutil.ResolveString(fs, "otlp-endpoint", ENV_KEY_OTLP_ENDPOINT, DEFAULT_OTLP_ENDPOINT, true)
	flags.TracingServiceName = configutil.ResolveString(fs, "tracing-service-name", ENV_KEY_TRACING_SVC_NAME, DEFAULT_TRACING_SVC_NAME, true)

	// Audit settings
	flags.AuditEnabled = configutil.ResolveBool(fs, "audit-enabled", ENV_KEY_AUDIT_ENABLED, DEFAULT_AUDIT_ENABLED)
	flags.AuditStorageType = configutil.ResolveString(fs, "audit-storage-type", ENV_KEY_AUDIT_STORAGE_TYPE, DEFAULT_AUDIT_STORAGE_TYPE, true)
	flags.AuditFilePath = configutil.ResolveString(fs, "audit-file-path", ENV_KEY_AUDIT_FILE_PATH, DEFAULT_AUDIT_FILE_PATH, true)
	flags.AuditQueueSize = configutil.ResolveInt(fs, "audit-queue-size", ENV_KEY_AUDIT_QUEUE_SIZE, DEFAULT_AUDIT_QUEUE_SIZE, false)
	flags.AuditWorkers = configutil.ResolveInt(fs, "audit-workers", ENV_KEY_AUDIT_WORKERS, DEFAULT_AUDIT_WORKERS, false)
	flags.AuditMaskIP = configutil.ResolveBool(fs, "audit-mask-ip", ENV_KEY_AUDIT_MASK_IP, DEFAULT_AUDIT_MASK_IP)

	// OpenAPI settings
	flags.OpenAPIEnabled = configutil.ResolveBool(fs, "openapi", ENV_KEY_OPENAPI_ENABLED, DEFAULT_OPENAPI_ENABLED)
	flags.OpenAPIPath = configutil.ResolveString(fs, "openapi-path", ENV_KEY_OPENAPI_PATH, DEFAULT_OPENAPI_PATH, true)
	flags.OpenAPIPrint = configutil.ResolveBool(fs, "openapi-print", ENV_KEY_OPENAPI_PRINT, DEFAULT_OPENAPI_PRINT)

	// Config UI settings
	flags.ConfigUIEnabled = configutil.ResolveBool(fs, "config-ui", ENV_KEY_CONFIG_UI_ENABLED, DEFAULT_CONFIG_UI_ENABLED)
	flags.ConfigUIPath = configutil.ResolveString(fs, "config-ui-path", ENV_KEY_CONFIG_UI_PATH, DEFAULT_CONFIG_UI_PATH, true)
	flags.ConfigUIToken = configutil.ResolveString(fs, "config-ui-token", ENV_KEY_CONFIG_UI_TOKEN, "", true)

	applyProfileDefaults(&flags, visited)

	// Hooks directory: when set, scan for hook files and optionally watch when empty
	flags.HooksDir = configutil.ResolveString(fs, "hooks-dir", ENV_KEY_HOOKS_DIR, DEFAULT_HOOKS_DIR, true)
	flags.HooksDir = strings.TrimSpace(flags.HooksDir)
	if flags.HooksDir != "" {
		flags.HooksDir = filepath.Clean(flags.HooksDir)
	}

	// Special flags
	flags.ShowVersion = *showVersion
	flags.ValidateConfig = *validateConfig
	flags.ValidateStrict = *validateStrict
	flags.Doctor = *doctor

	// Resolve HooksFiles:
	// 1) explicit -hooks-dir / HOOKS_DIR (non-empty) => directory mode
	// 2) explicit -hooks / HOOKS => single-file mode
	// 3) otherwise => default directory mode
	hooksDirEnvRaw, hooksDirEnvSet := os.LookupEnv(ENV_KEY_HOOKS_DIR)
	hooksDirExplicit := visited["hooks-dir"] || (hooksDirEnvSet && strings.TrimSpace(hooksDirEnvRaw) != "")
	_, hooksEnvSet := os.LookupEnv(ENV_KEY_HOOKS)
	hooksEnv := env.GetTrimmed(ENV_KEY_HOOKS, "")
	hooksExplicit := visited["hooks"] || hooksEnvSet

	useHooksDir := false
	if hooksDirExplicit && flags.HooksDir != "" {
		useHooksDir = true
	} else if !hooksExplicit && flags.HooksDir != "" {
		useHooksDir = true
	}

	if useHooksDir {
		// Scan directory for *.json, *.yaml, *.yml
		scanned, err := hooksdir.ScanHookFiles(flags.HooksDir)
		if err != nil {
			if !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "Error scanning hooks-dir %s: %v\n", flags.HooksDir, err)
			}
			// Directory may not exist yet (e.g. for Config UI save); leave HooksFiles empty
			flags.HooksFiles = hook.HooksFiles{}
		} else {
			flags.HooksFiles = scanned
		}
	} else {
		// Explicit file mode must not retain the default directory, otherwise
		// validation and startup incorrectly treat an empty file set as watchable.
		flags.HooksDir = ""
		if len(hooksFiles) > 0 {
			flags.HooksFiles = hooksFiles
		} else if hooksEnv != "" {
			// Try environment variable.
			hooks := strings.Split(hooksEnv, ",")
			for _, hookPath := range hooks {
				hookPath = strings.TrimSpace(hookPath)
				if hookPath != "" {
					if err := flags.HooksFiles.Set(hookPath); err != nil {
						fmt.Fprintf(os.Stderr, "Error parsing hooks from environment variable: %v\n", err)
					}
				}
			}
		}
	}

	// Update global HooksFiles
	rules.LockHooksFiles()
	rules.HooksFiles = flags.HooksFiles
	rules.UnlockHooksFiles()

	if len(responseHeaders) > 0 {
		flags.ResponseHeaders = responseHeaders
	}

	return flags
}

// applyProfileDefaults applies opinionated defaults without overriding explicit
// CLI flags or environment variables. The compat profile intentionally leaves
// historical behaviour unchanged.
func applyProfileDefaults(appFlags *AppFlags, visited map[string]bool) {
	if appFlags.Profile != "secure" {
		return
	}

	if !configWasSet(visited, "http-methods", ENV_KEY_HTTP_METHODS) {
		appFlags.HttpMethods = "POST"
	}
	if !configWasSet(visited, "strict-mode", ENV_KEY_STRICT_MODE) {
		appFlags.StrictMode = true
	}
	if !configWasSet(visited, "rate-limit-enabled", ENV_KEY_RATE_LIMIT_ENABLED) {
		appFlags.RateLimitEnabled = true
	}
	if !configWasSet(visited, "audit-enabled", ENV_KEY_AUDIT_ENABLED) {
		appFlags.AuditEnabled = true
	}
	if !configWasSet(visited, "x-request-id", ENV_KEY_X_REQUEST_ID) {
		appFlags.UseXRequestID = true
	}
}

func configWasSet(visited map[string]bool, flagName, envName string) bool {
	if visited[flagName] {
		return true
	}
	value, ok := os.LookupEnv(envName)
	return ok && strings.TrimSpace(value) != ""
}
