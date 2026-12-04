package main

import (
	"context"
	"embed"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/soulteary/webhook/internal/audit"
	"github.com/soulteary/webhook/internal/cli"
	"github.com/soulteary/webhook/internal/doctor"
	"github.com/soulteary/webhook/internal/flags"
	"github.com/soulteary/webhook/internal/i18n"
	"github.com/soulteary/webhook/internal/logger"
	"github.com/soulteary/webhook/internal/monitor"
	"github.com/soulteary/webhook/internal/openapi"
	"github.com/soulteary/webhook/internal/pidfile"
	"github.com/soulteary/webhook/internal/platform"
	"github.com/soulteary/webhook/internal/rules"
	"github.com/soulteary/webhook/internal/server"
	"github.com/soulteary/webhook/internal/tracing"
	"github.com/soulteary/webhook/internal/version"
)

//go:embed locales/*.yaml
var WebhookLocales embed.FS

func NeedEchoVersionInfo(appFlags flags.AppFlags) bool {
	if !appFlags.ShowVersion {
		return false
	}
	i18n.Println(i18n.MSG_WEBHOOK_VERSION, version.Version)
	return true
}

func prepareHooksFilesAndValidate(appFlags flags.AppFlags) *flags.ValidationResult {
	return flags.Validate(appFlags)
}

func printValidationErrors(validation *flags.ValidationResult) {
	fmt.Fprintf(os.Stderr, "%s\n", i18n.Sprintf(i18n.MSG_CONFIG_VALIDATION_FAILED, len(validation.Errors)))
	for _, err := range validation.Errors {
		fmt.Fprintf(os.Stderr, "  - %s\n", err.Error())
	}
}

func NeedValidateConfig(appFlags flags.AppFlags) (done bool, code int) {
	if !appFlags.ValidateConfig {
		return false, 0
	}
	validation := prepareHooksFilesAndValidate(appFlags)
	if validation.HasErrors() {
		printValidationErrors(validation)
		return true, 1
	}
	fmt.Println(i18n.Sprintf(i18n.MSG_CONFIG_VALIDATION_PASSED))
	return true, 0
}

func NeedDoctor(appFlags flags.AppFlags) (done bool, code int) {
	if !appFlags.Doctor {
		return false, 0
	}
	checks := doctor.Run(appFlags)
	for _, check := range checks {
		status := "ok"
		writer := os.Stdout
		if !check.OK {
			status = "error"
			writer = os.Stderr
		}
		fmt.Fprintf(writer, "[%s] %s: %s\n", status, check.Subject, check.Detail)
	}
	if doctor.HasFailures(checks) {
		return true, 1
	}
	return true, 0
}

func CheckPrivilegesParamsCorrect(appFlags flags.AppFlags) bool {
	if (appFlags.SetUID != 0 || appFlags.SetGID != 0) && (appFlags.SetUID == 0 || appFlags.SetGID == 0) {
		i18n.Println(i18n.MSG_SETUID_OR_SETGID_ERROR)
		return false
	}
	return true
}

func GetNetAddr(appFlags flags.AppFlags, logQueue *[]string) (string, *net.Listener) {
	addr := fmt.Sprintf("%s:%d", appFlags.Host, appFlags.Port)
	// Open listener early so we can drop privileges.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		*logQueue = append(*logQueue, i18n.Sprintf(i18n.ERR_SERVER_LISTENING_PORT, err))
	}
	return addr, &ln
}

func DropPrivileges(appFlags flags.AppFlags, logQueue *[]string) {
	if appFlags.SetUID != 0 {
		err := platform.DropPrivileges(appFlags.SetUID, appFlags.SetGID)
		if err != nil {
			*logQueue = append(*logQueue, i18n.Sprintf(i18n.ERR_SERVER_LISTENING_PRIVILEGES, err))
		}
	}
}

func SetupLogger(appFlags flags.AppFlags, logQueue *[]string) error {
	// 初始化日志系统
	err := logger.Init(appFlags.Verbose, appFlags.Debug, appFlags.LogPath, false)
	if err != nil {
		*logQueue = append(*logQueue, i18n.Sprintf(i18n.ERR_SERVER_OPENING_LOG_FILE, appFlags.LogPath, err))
		return err
	}
	return nil
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(rawArgs []string) int {
	return runWithShutdown(rawArgs, func(reload, shutdown func(), pid *pidfile.PIDFile) {
		platform.SetupSignalsWithShutdown(nil, reload, shutdown, pid, nil)
		select {}
	})
}

func runWithShutdown(rawArgs []string, waitForShutdown func(reload, shutdown func(), pid *pidfile.PIDFile)) int {
	if cli.IsInit(rawArgs) {
		return cli.RunInit(rawArgs[1:], os.Stdout, os.Stderr)
	}
	appFlags := flags.ParseArgs(cli.Normalize(rawArgs))

	if err := i18n.InitLocaleByFiles(appFlags.I18nDir, WebhookLocales); err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize i18n: %v\n", err)
		return 1
	}
	i18n.SetGlobalLocale(appFlags.Lang)

	if NeedEchoVersionInfo(appFlags) {
		return 0
	}
	if done, code := NeedValidateConfig(appFlags); done {
		return code
	}
	if done, code := NeedDoctor(appFlags); done {
		return code
	}
	if !CheckPrivilegesParamsCorrect(appFlags) {
		return 1
	}

	if appFlags.Debug || appFlags.LogPath != "" {
		appFlags.Verbose = true
	}

	validationResult := prepareHooksFilesAndValidate(appFlags)
	if validationResult.HasErrors() {
		printValidationErrors(validationResult)
		return 1
	}

	// logQueue is a queue for log messages encountered during startup. We need
	// to queue the messages so that we can handle any privilege dropping and
	// log file opening prior to writing our first log message.
	var logQueue []string

	// set up net listener and get listening address
	addr, ln := GetNetAddr(appFlags, &logQueue)
	if *ln != nil {
		defer func() { _ = (*ln).Close() }()
	}
	// drop privileges
	DropPrivileges(appFlags, &logQueue)
	// setup logger
	err := SetupLogger(appFlags, &logQueue)
	if err != nil {
		// 如果日志初始化失败，使用标准输出输出错误信息
		for i := range logQueue {
			fmt.Fprintln(os.Stderr, logQueue[i])
		}
		return 1
	}

	if len(logQueue) != 0 {
		for i := range logQueue {
			logger.Error(logQueue[i])
		}
		return 1
	}

	// Create pidfile
	var pidFile *pidfile.PIDFile
	if appFlags.PidPath != "" {
		var err error

		pidFile, err = pidfile.New(appFlags.PidPath)
		if err != nil {
			logger.Fatalf("%s %v", i18n.ERR_CREATING_PID_FILE, err)
		}

		defer func() {
			// NOTE(moorereason): my testing shows that this doesn't work with
			// ^C, so we also do a Remove in the signal handler elsewhere.
			if nerr := pidFile.Remove(); nerr != nil {
				logger.Error(fmt.Sprintf("%v", nerr))
			}
		}()
	}

	logger.Info(i18n.Sprintf(i18n.MSG_SERVER_IS_STARTING, version.Version))

	// 初始化追踪系统
	if appFlags.TracingEnabled {
		tracingConfig := tracing.TracingConfig{
			Enabled:        appFlags.TracingEnabled,
			ServiceName:    appFlags.TracingServiceName,
			ServiceVersion: version.Version,
			OTLPEndpoint:   appFlags.OTLPEndpoint,
		}
		if err := tracing.Init(tracingConfig); err != nil {
			logger.Warnf("failed to initialize tracing: %v", err)
		} else {
			logger.Infof("tracing enabled: service=%s, endpoint=%s", appFlags.TracingServiceName, appFlags.OTLPEndpoint)
		}
	}

	// 初始化审计日志系统
	if appFlags.AuditEnabled {
		if err := audit.Init(appFlags); err != nil {
			logger.Warnf("failed to initialize audit logging: %v", err)
		}
	}

	// Load initial hooks with the same strict and semantic policy used by
	// watchers and signal-triggered reloads.
	hookLoadOptions := monitor.HookLoadOptions(appFlags)
	if err := rules.ParseAndLoadHooksWithOptions(appFlags.AsTemplate, hookLoadOptions); err != nil {
		logger.Fatalf("couldn't load initial hooks: %v", err)
	}

	// 使用 -hooks-dir 时允许暂时无 hook（空目录或待监控）
	if !appFlags.Verbose && !appFlags.NoPanic && rules.LenLoadedHooks() == 0 && appFlags.HooksDir == "" {
		logger.Fatalln(i18n.Sprintf(i18n.ERR_COULD_NOT_LOAD_ANY_HOOKS))
	}

	// -hotreload 或 -hooks-dir 时启动监控（-hooks-dir 时始终监控目录）
	if appFlags.HotReload || appFlags.HooksDir != "" {
		monitor.ApplyWatcher(appFlags)
	}

	if appFlags.OpenAPIEnabled && appFlags.OpenAPIPrint {
		spec, err := openapi.Spec(appFlags, "http://"+addr)
		if err != nil {
			logger.Warnf("openapi spec generation failed: %v", err)
		} else {
			fmt.Print(string(spec))
		}
	}

	// 启动服务器
	httpServer := server.Launch(appFlags, addr, *ln)

	// 设置优雅关闭回调
	shutdownFn := func() {
		// 先停 HTTP 服务并等待异步 hook 结束，它们收尾时还要写审计和追踪
		if httpServer != nil {
			// 设置最大等待时间为 30 秒
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := httpServer.Shutdown(ctx); err != nil {
				logger.Errorf("error during graceful shutdown: %v", err)
			}
		}

		// 关闭审计日志系统
		if audit.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := audit.Shutdown(ctx); err != nil {
				logger.Warnf("error shutting down audit logging: %v", err)
			}
		}

		// 关闭追踪系统
		if tracing.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := tracing.Shutdown(ctx); err != nil {
				logger.Warnf("error shutting down tracing: %v", err)
			} else {
				logger.Info("tracing shutdown completed")
			}
		}
	}

	// Set the OS signal watcher with the same validation policy used by file
	// watchers, so SIGHUP/SIGUSR1 cannot bypass strict reload validation.
	reloadFn := func() {
		rules.ReloadAllHooksWithOptions(appFlags.AsTemplate, hookLoadOptions)
	}
	waitForShutdown(reloadFn, shutdownFn, pidFile)
	return 0
}
