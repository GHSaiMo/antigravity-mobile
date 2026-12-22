package cockpit

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

var (
	quitCockpitAppFn       = QuitCockpitApp
	cockpitPortListeningFn = IsCockpitListening
	cockpitRemoveGOOS      = func() string { return runtime.GOOS }
)

var cockpitRemoveEnvKeys = []string{
	"MULTIGRAVITY_ACCOUNT_BACKEND",
	"COCKPIT_REPORT_TOKEN",
	"COCKPIT_REPORT_PORT",
	"COCKPIT_DATA_DIR",
	"COCKPIT_TOOLS_DATA_DIR",
	"COCKPIT_LAZY_REFRESH_COOLDOWN_SEC",
}

func runCockpitRemoveCmd(args []string) {
	if err := runCockpitRemoveIO(args, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
}

func readRawCockpitServerInfoFromDir(dataDir string) (*CockpitServerInfo, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, os.ErrNotExist
	}
	bytes, err := os.ReadFile(filepath.Join(dataDir, "server.json"))
	if err != nil {
		return nil, err
	}
	var info CockpitServerInfo
	if err := json.Unmarshal(bytes, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

type cockpitPortCheck struct {
	Port  int
	Label string
}

func buildCockpitVerifyPorts(wsPort, reportPort int) []cockpitPortCheck {
	var checks []cockpitPortCheck
	seen := make(map[int]bool)
	add := func(port int, label string) {
		if port <= 0 || seen[port] {
			return
		}
		seen[port] = true
		checks = append(checks, cockpitPortCheck{Port: port, Label: label})
	}
	if wsPort > 0 {
		add(wsPort, "WebSocket")
	}
	add(19528, "WebSocket")
	if reportPort > 0 {
		add(reportPort, "HTTP Report")
	}
	add(18081, "HTTP Report")
	return checks
}

func findExternalCockpitShellEnvVars(envFileValues map[string]string) []string {
	keysToCheck := append([]string{"MGY_ACCOUNT_BACKEND"}, cockpitRemoveEnvKeys...)
	var external []string
	for _, k := range keysToCheck {
		procVal := strings.TrimSpace(os.Getenv(k))
		if procVal == "" {
			continue
		}
		fileVal, inFile := envFileValues[k]
		if !inFile || strings.TrimSpace(fileVal) != procVal {
			external = append(external, k)
		}
	}
	return external
}

func runCockpitRemoveIO(args []string, in io.Reader, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dryRunFlag := fs.Bool("dry-run", false, i18n.T(
		"演练模式：仅展示将执行的解绑操作，不修改任何文件或停止进程",
		"Preview actions without modifying any files or stopping processes",
	))
	yesFlag := fs.Bool("yes", false, i18n.T(
		"跳过交互确认直接执行解绑",
		"Skip interactive confirmation prompts",
	))
	yesShortFlag := fs.Bool("y", false, i18n.T(
		"跳过交互确认直接执行解绑（--yes 简写）",
		"Skip interactive confirmation prompts (shorthand for --yes)",
	))
	keepRunningFlag := fs.Bool("keep-running", false, i18n.T(
		"仅解绑配置，不停止正在运行的 Cockpit Tools 桌面进程",
		"Disconnect integration without stopping the running Cockpit Tools process",
	))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	dryRun := *dryRunFlag
	autoYes := *yesFlag || *yesShortFlag
	keepRunning := *keepRunningFlag
	reader := bufio.NewReader(in)

	// Step 0: Strictly read-only inspection (never creates directories or symlinks)
	envPath, envValues, envReadErr := config.ReadActiveEnvValues()
	if envReadErr != nil {
		return fmt.Errorf(i18n.T("无法读取环境配置文件 %s: %w", "failed to read env file %s: %w"), envPath, envReadErr)
	}
	var envKeysPresent []string
	for _, k := range cockpitRemoveEnvKeys {
		if _, ok := envValues[k]; ok {
			envKeysPresent = append(envKeysPresent, k)
		}
	}
	externalShellVars := findExternalCockpitShellEnvVars(envValues)

	dataDir, dataDirExists, _ := peekCockpitDataDir()
	existingDirs := detectExistingCockpitDirs()
	var serverInfo *CockpitServerInfo
	if dataDirExists {
		if sInfo, sErr := readRawCockpitServerInfoFromDir(dataDir); sErr == nil {
			serverInfo = sInfo
		}
	}

	previewReset, previewErr := ResetCockpitIntegrationSettings(true)
	wsPort := 0
	if serverInfo != nil && serverInfo.WsPort > 0 {
		wsPort = serverInfo.WsPort
	}
	reportPort := 0
	if previewReset != nil && previewReset.ReportPort > 0 {
		reportPort = previewReset.ReportPort
	}
	verifyPorts := buildCockpitVerifyPorts(wsPort, reportPort)

	isRunning := cockpitProcessChecker()
	ptInstalled := isPowerToolsInstalled()

	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"🛸 Multigravity (mgy) - 解绑 Cockpit Tools 联动",
		"🛸 Multigravity (mgy) - Disconnect Cockpit Tools Integration",
	))
	fmt.Fprintln(out, "================================================================================")
	if dryRun {
		fmt.Fprintln(out, i18n.T(
			"🔍 [演练模式 --dry-run] 仅展示计划动作，不会写入文件或停止进程。",
			"🔍 [Dry Run --dry-run] Previewing planned actions; no files will be modified and no processes will be stopped.",
		))
		fmt.Fprintln(out)
	}

	fmt.Fprintln(out, i18n.T("📋 将执行的安全解绑范围:", "📋 Planned Safe Disconnect Actions:"))
	fmt.Fprintf(out, i18n.T(
		"   1. 写入 MGY_ACCOUNT_BACKEND=none 至 %s",
		"   1. Write MGY_ACCOUNT_BACKEND=none to %s",
	), envPath)
	if len(envKeysPresent) > 0 {
		fmt.Fprintf(out, i18n.T(
			" 并移除旧联动变量 (%s)",
			" and remove legacy Cockpit overrides (%s)",
		), strings.Join(envKeysPresent, ", "))
	}
	fmt.Fprintln(out)

	if previewErr != nil {
		fmt.Fprintf(out, i18n.T(
			"   2. ⚠️  检查 Cockpit 配置文件失败（将跳过改写）: %v\n",
			"   2. ⚠️  Could not parse Cockpit config.json (will skip editing): %v\n",
		), previewErr)
	} else if previewReset != nil && previewReset.ConfigFound && previewReset.Changed {
		fmt.Fprintf(out, i18n.T(
			"   2. 仅回滚 %s 中由 mgy 管理的字段: %s\n",
			"   2. Revert only mgy-managed fields in %s: %s\n",
		), previewReset.ConfigPath, strings.Join(previewReset.ChangedFields, ", "))
	} else if previewReset != nil && previewReset.ConfigFound {
		fmt.Fprintf(out, i18n.T(
			"   2. %s 无需改动（联动字段已处于关闭/清空状态）\n",
			"   2. %s already clean (no mgy-managed fields need reverting)\n",
		), previewReset.ConfigPath)
	} else {
		fmt.Fprintln(out, i18n.T(
			"   2. 未检测到 Cockpit Tools config.json（跳过配置回滚）",
			"   2. No Cockpit Tools config.json found (skipping config revert)",
		))
	}

	if isRunning {
		if keepRunning {
			fmt.Fprintln(out, i18n.T(
				"   3. Cockpit Tools 正在运行（因指定 --keep-running 将保持运行）",
				"   3. Cockpit Tools is running (will keep running due to --keep-running)",
			))
		} else {
			fmt.Fprintln(out, i18n.T(
				"   3. Cockpit Tools 正在运行（执行时可选择优雅停止进程）",
				"   3. Cockpit Tools is running (will offer to stop it gracefully)",
			))
		}
	} else {
		fmt.Fprintln(out, i18n.T(
			"   3. Cockpit Tools 当前未运行",
			"   3. Cockpit Tools is not currently running",
		))
	}

	fmt.Fprintln(out, i18n.T(
		"   4. 🛡️  数据安全红线：不会删除 ~/.cockpit_tools 内的加密账号库（含可能保存的 Codex/Cursor 等多平台账号），也不会调用第三方系统卸载器。",
		"   4. 🛡️  Safety boundary: encrypted account data under ~/.cockpit_tools (which may include accounts for other tools like Codex/Cursor) will NOT be deleted, and no third-party OS uninstaller will be invoked.",
	))
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	if dryRun {
		fmt.Fprintln(out, i18n.T("🔎 当前端口状态:", "🔎 Current Port Status:"))
		writeCockpitPortVerification(out, verifyPorts)
		writeCockpitManualUninstallGuidance(out, existingDirs)
		fmt.Fprintln(out, i18n.T(
			"✅ 演练完成：未修改任何文件，未停止任何进程。",
			"✅ Dry run complete: no files were modified and no processes were stopped.",
		))
		fmt.Fprintln(out, "================================================================================")
		return nil
	}

	targetBackendMode := string(AccountBackendModeNone)
	if !autoYes {
		if ptInstalled {
			fmt.Fprintln(out, i18n.T(
				"💡 检测到本机同时存在 Power Tools 多账号数据。",
				"💡 Power Tools multi-account data was also detected on this machine.",
			))
			fmt.Fprintln(out, i18n.T(
				"   • [1] 彻底关闭多账号后端 (MGY_ACCOUNT_BACKEND=none，仅用本地 Antigravity LS 监控主号) [默认]",
				"   • [1] Disable multi-account backend completely (MGY_ACCOUNT_BACKEND=none; active account via local LS only) [default]",
			))
			fmt.Fprintln(out, i18n.T(
				"   • [2] 切换为 Power Tools 后端 (MGY_ACCOUNT_BACKEND=powertools)",
				"   • [2] Switch backend to Power Tools (MGY_ACCOUNT_BACKEND=powertools)",
			))
			fmt.Fprint(out, i18n.T("请选择 [1/2]: ", "Choose [1/2]: "))
			choice, _ := reader.ReadString('\n')
			choice = strings.TrimSpace(strings.ToLower(choice))
			if choice == "2" || choice == "powertools" {
				targetBackendMode = string(AccountBackendModePowerTools)
			}
		}

		fmt.Fprint(out, i18n.T(
			"确认执行解绑操作？[Y/n]: ",
			"Proceed with disconnecting Cockpit Tools integration? [Y/n]: ",
		))
		confirm, _ := reader.ReadString('\n')
		confirm = strings.TrimSpace(strings.ToLower(confirm))
		if confirm == "n" || confirm == "no" {
			fmt.Fprintln(out, i18n.T("ℹ️  已取消，未做任何修改。", "ℹ️  Cancelled; no changes were made."))
			return nil
		}
	}

	// Step 1: Remove legacy Cockpit overrides from .env and persist MGY_ACCOUNT_BACKEND
	_, removedEnvKeys, err := config.RemoveEnvVariables(cockpitRemoveEnvKeys)
	if err != nil {
		return fmt.Errorf(i18n.T("清理 %s 失败: %w", "failed to clean %s: %w"), envPath, err)
	}
	updatedEnvPath, err := config.UpdateEnvVariables(map[string]string{
		"MGY_ACCOUNT_BACKEND": targetBackendMode,
	})
	if err != nil {
		return fmt.Errorf(i18n.T("写入 %s 失败: %w", "failed to update %s: %w"), envPath, err)
	}
	fmt.Fprintf(out, i18n.T(
		"✅ 已写入 MGY_ACCOUNT_BACKEND=%s 至 %s\n",
		"✅ Saved MGY_ACCOUNT_BACKEND=%s to %s\n",
	), targetBackendMode, updatedEnvPath)
	if len(removedEnvKeys) > 0 {
		fmt.Fprintf(out, i18n.T(
			"   • 已移除 .env 中的 Cockpit 联动项: %s\n",
			"   • Removed Cockpit overrides from .env: %s\n",
		), strings.Join(removedEnvKeys, ", "))
	}

	// Step 2: Revert only mgy-managed fields in Cockpit Tools' config.json (if present)
	if previewErr != nil {
		fmt.Fprintf(out, i18n.T(
			"⚠️  已跳过 Cockpit config.json 回滚（原文件解析失败: %v）\n",
			"⚠️  Skipped Cockpit config.json revert (parse error: %v)\n",
		), previewErr)
	} else {
		resetRes, rErr := ResetCockpitIntegrationSettings(false)
		if rErr != nil {
			fmt.Fprintf(errOut, i18n.T(
				"⚠️  回滚 Cockpit config.json 失败: %v\n",
				"⚠️  Failed to revert Cockpit config.json: %v\n",
			), rErr)
		} else if resetRes != nil && resetRes.ConfigFound {
			if resetRes.Changed {
				fmt.Fprintf(out, i18n.T(
					"✅ 已安全回滚 %s 中的 mgy 联动字段: %s\n",
					"✅ Safely reverted mgy-managed fields in %s: %s\n",
				), resetRes.ConfigPath, strings.Join(resetRes.ChangedFields, ", "))
				if resetRes.BackupPath != "" {
					fmt.Fprintf(out, i18n.T(
						"   • 原配置已备份至: %s\n",
						"   • Previous config backed up to: %s\n",
					), resetRes.BackupPath)
				}
			} else {
				fmt.Fprintf(out, i18n.T(
					"ℹ️  %s 无需修改（未发现需回滚的 mgy 联动字段）。\n",
					"ℹ️  No changes needed in %s (mgy-managed fields were already clean).\n",
				), resetRes.ConfigPath)
			}
			if resetRes.HasAutoRefresh {
				fmt.Fprintf(out, i18n.T(
					"   • 已保留 auto_refresh_minutes (%d) 不变，避免擅自恢复上游轮询；如需调整可在 Cockpit Tools 界面设置。\n",
					"   • Kept auto_refresh_minutes (%d) unchanged to avoid unexpectedly resuming upstream polling; adjust inside Cockpit Tools if desired.\n",
				), resetRes.AutoRefreshMinutes)
			}
		}
	}

	// Step 3: Optionally stop the running Cockpit Tools desktop process
	stoppedProcess := false
	keptProcessRunning := false
	if isRunning {
		if keepRunning {
			keptProcessRunning = true
		} else {
			shouldStop := true
			if !autoYes {
				fmt.Fprint(out, i18n.T(
					"Cockpit Tools 桌面进程正在运行，是否立即优雅停止？（若同时用于 Codex/Cursor 等其他工具可输入 N 保留）[Y/n]: ",
					"Cockpit Tools is currently running. Stop it gracefully now? (Choose N if you use it for other tools) [Y/n]: ",
				))
				stopInput, _ := reader.ReadString('\n')
				stopInput = strings.TrimSpace(strings.ToLower(stopInput))
				if stopInput == "n" || stopInput == "no" {
					shouldStop = false
				}
			}
			if shouldStop {
				fmt.Fprintln(out, i18n.T(
					"🛑 正在优雅停止 Cockpit Tools 桌面进程...",
					"🛑 Stopping Cockpit Tools desktop process gracefully...",
				))
				if qErr := quitCockpitAppFn(); qErr != nil {
					fmt.Fprintf(errOut, i18n.T(
						"⚠️  未能完全停止 Cockpit Tools 进程: %v（请手动从系统托盘/菜单栏退出）\n",
						"⚠️  Could not fully stop Cockpit Tools: %v (please quit it manually from the system tray / menu bar)\n",
					), qErr)
				} else {
					stoppedProcess = true
					fmt.Fprintln(out, i18n.T(
						"✅ Cockpit Tools 进程已停止。",
						"✅ Cockpit Tools process stopped.",
					))
				}
			} else {
				keptProcessRunning = true
			}
		}
	}

	// Step 4: Cache invalidation & live verification
	InvalidatePortCache()
	invalidateCockpitConfigCache()

	fmt.Fprintln(out, "--------------------------------------------------------------------------------")
	fmt.Fprintln(out, i18n.T("🔎 解绑结果核验:", "🔎 Post-Disconnect Verification:"))
	stillRunning := cockpitProcessChecker()
	if stillRunning {
		if keptProcessRunning {
			fmt.Fprintln(out, i18n.T(
				"   • Cockpit Tools 进程: ℹ️  按要求保持运行（如需让 report_enabled: false 立即关闭 HTTP 端口，请手动重启一次 Cockpit Tools）",
				"   • Cockpit Tools process: ℹ️  Kept running as requested (restart Cockpit Tools manually if you want report_enabled: false to close the HTTP port immediately)",
			))
		} else {
			fmt.Fprintln(out, i18n.T(
				"   • Cockpit Tools 进程: ⚠️  仍检测到运行中，请手动退出",
				"   • Cockpit Tools process: ⚠️  Still detected as running; please quit it manually",
			))
		}
	} else if stoppedProcess {
		fmt.Fprintln(out, i18n.T(
			"   • Cockpit Tools 进程: ✅ 已停止",
			"   • Cockpit Tools process: ✅ Stopped",
		))
	} else {
		fmt.Fprintln(out, i18n.T(
			"   • Cockpit Tools 进程: ✅ 未运行",
			"   • Cockpit Tools process: ✅ Not running",
		))
	}
	writeCockpitPortVerification(out, verifyPorts)

	if len(externalShellVars) > 0 {
		fmt.Fprintf(out, i18n.T(
			"\n⚠️  检测到当前终端环境外部导出了以下变量: %s\n   外部环境变量优先级高于 .env，请在您的 Shell 配置中移除它们以免覆盖解绑设置。\n",
			"\n⚠️  Detected externally exported shell variable(s): %s\n   Shell environment variables take precedence over .env; unset/remove them from your shell profile so they do not override this setting.\n",
		), strings.Join(externalShellVars, ", "))
	}

	// Step 5: Gateway restart reminder, reconnect hint, and OS-specific manual uninstall guidance
	fmt.Fprintln(out, i18n.T("\n💡 后续提示:", "\n💡 Next Steps:"))
	fmt.Fprintln(out, i18n.T(
		"   • 若 mgy 网关当前正在运行，请重启 mgy（或运行 `mgy service restart`）使新配置立即生效。",
		"   • If the mgy gateway is currently running, restart mgy (or run `mgy service restart`) to apply immediately.",
	))
	if targetBackendMode == string(AccountBackendModeNone) {
		fmt.Fprintln(out, i18n.T(
			"   • 之后 mgy 将仅直读本地 Antigravity Language Server 监控当前主号，不再自动读写 ~/.cockpit_tools。",
			"   • mgy will now read active-account quota directly from the local Antigravity Language Server and will not touch ~/.cockpit_tools.",
		))
		if ptInstalled && autoYes {
			fmt.Fprintln(out, i18n.T(
				"   • 检测到本机存在 Power Tools，如需改用 Power Tools 可在 .env 中设置 MGY_ACCOUNT_BACKEND=powertools。",
				"   • Power Tools was also detected; set MGY_ACCOUNT_BACKEND=powertools in .env if you want to switch to it instead.",
			))
		}
	}
	fmt.Fprintln(out, i18n.T(
		"   • 如未来需要重新绑定 Cockpit Tools，直接运行 `mgy cockpit` 即可自动恢复联动。",
		"   • To reconnect Cockpit Tools later, simply run `mgy cockpit` again.",
	))

	writeCockpitManualUninstallGuidance(out, existingDirs)
	fmt.Fprintln(out, "================================================================================")
	return nil
}

func writeCockpitPortVerification(out io.Writer, checks []cockpitPortCheck) {
	for _, c := range checks {
		if cockpitPortListeningFn(c.Port, 300*time.Millisecond) {
			fmt.Fprintf(out, i18n.T(
				"   • 端口 127.0.0.1:%d (%s): ⚠️  仍在监听\n",
				"   • Port 127.0.0.1:%d (%s): ⚠️  Still listening\n",
			), c.Port, c.Label)
		} else {
			fmt.Fprintf(out, i18n.T(
				"   • 端口 127.0.0.1:%d (%s): ✅ 未占用\n",
				"   • Port 127.0.0.1:%d (%s): ✅ Not listening\n",
			), c.Port, c.Label)
		}
	}
}

func writeCockpitManualUninstallGuidance(out io.Writer, existingDirs []CockpitDirEntry) {
	fmt.Fprintln(out, i18n.T(
		"\n🧹 如需彻底卸载第三方应用 Cockpit Tools（可选，手动执行）:",
		"\n🧹 Optional: Manually Uninstall Third-Party Cockpit Tools:",
	))
	switch cockpitRemoveGOOS() {
	case "windows":
		fmt.Fprintln(out, i18n.T(
			"   • 卸载程序: 打开 Windows「设置 -> 应用 -> 已安装的应用」，找到 Cockpit Tools 并卸载。",
			"   • Uninstall app: Open Windows Settings -> Apps -> Installed apps, find Cockpit Tools, and uninstall it.",
		))
	case "darwin":
		fmt.Fprintln(out, i18n.T(
			"   • 卸载程序: 将 /Applications/Cockpit Tools.app 移至废纸篓。",
			"   • Uninstall app: Move /Applications/Cockpit Tools.app to the Trash.",
		))
	default:
		fmt.Fprintln(out, i18n.T(
			"   • 卸载程序: 通过对应包管理器卸载 Cockpit Tools，或删除本地 AppImage 可执行文件。",
			"   • Uninstall app: Uninstall Cockpit Tools via your package manager or remove its AppImage binary.",
		))
	}
	if len(existingDirs) > 0 {
		fmt.Fprintln(out, i18n.T(
			"   • 检测到的本地 Cockpit Tools 数据路径（内含加密账号库，仅确认不再需要任何平台账号备份后再手动删除）:",
			"   • Detected local Cockpit Tools data path(s) (contain encrypted account vaults; remove manually ONLY if you no longer need any saved accounts across all platforms):",
		))
		for _, entry := range existingDirs {
			if entry.IsSymlink && entry.Target != "" {
				fmt.Fprintf(out, "     - %s (symlink -> %s)\n", entry.Path, entry.Target)
			} else if entry.IsSymlink {
				fmt.Fprintf(out, "     - %s (symlink)\n", entry.Path)
			} else {
				fmt.Fprintf(out, "     - %s\n", entry.Path)
			}
		}
	}
}

// ensureCockpitBackendReenabledIO clears MGY_ACCOUNT_BACKEND=none in ~/.multigravity/.env
// when a user explicitly runs a Cockpit setup/enable/token command after previously removing it.
func ensureCockpitBackendReenabledIO(out, errOut io.Writer) {
	if !IsAccountBackendDisabled() {
		return
	}
	envPath, envValues, err := config.ReadActiveEnvValues()
	if err != nil {
		fmt.Fprintf(errOut, i18n.T(
			"⚠️  当前 MGY_ACCOUNT_BACKEND=none，但无法读取 %s 自动恢复: %v\n",
			"⚠️  MGY_ACCOUNT_BACKEND is currently disabled, and %s could not be read to re-enable it automatically: %v\n",
		), envPath, err)
		return
	}

	var keysToClear []string
	for _, k := range []string{"MGY_ACCOUNT_BACKEND", "MULTIGRAVITY_ACCOUNT_BACKEND"} {
		if v, ok := envValues[k]; ok {
			norm := strings.ToLower(strings.TrimSpace(v))
			if norm == "none" || norm == "off" || norm == "disabled" || norm == "disable" || norm == "false" {
				keysToClear = append(keysToClear, k)
			}
		}
	}

	if len(keysToClear) > 0 {
		if _, removed, rErr := config.RemoveEnvVariables(keysToClear); rErr != nil {
			fmt.Fprintf(errOut, i18n.T(
				"⚠️  未能自动移除 %s 中的 MGY_ACCOUNT_BACKEND=none: %v\n",
				"⚠️  Failed to clear MGY_ACCOUNT_BACKEND=none from %s automatically: %v\n",
			), envPath, rErr)
			return
		} else if len(removed) > 0 {
			fmt.Fprintf(out, i18n.T(
				"🔄 已清除此前的解绑配置 (%s=none)（文件: %s），自动恢复为默认检测模式（如网关正在运行请重启 mgy 生效）。\n",
				"🔄 Cleared previous disconnect override (%s=none) from %s so mgy reconnects automatically (restart mgy if already running).\n",
			), strings.Join(removed, ", "), envPath)
		}
	}

	if IsAccountBackendDisabled() {
		fmt.Fprintln(out, i18n.T(
			"⚠️  当前终端环境仍设置了 MGY_ACCOUNT_BACKEND=none，请先取消该外部环境变量后再启动 mgy。",
			"⚠️  MGY_ACCOUNT_BACKEND=none is still set in your shell environment; unset it before starting mgy.",
		))
	}
}
