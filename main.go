package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const version = "1.0.0"
const usage = `apps-factory • local Apple app verification
  doctor    Check tools and simulator availability [--app NAME | --all] [--release]
  agents    Write starter AGENTS.md without overwriting an existing file
  auth      Validate a team key against Apple [auth login] --app NAME
  status    Read build processing state --app NAME [--version V --build N --wait]
  distribute Assign a valid build --app NAME --version V --build N --group NAME [--execute]
  release   Request manual release after approval --app NAME --version V --build N [--execute]
  sync      Upload listing text or PNGs --app NAME --version V [--screenshots DIR] [--execute]
  submit    Request App Review --app NAME --version V --build N [--execute]
  screenshots Capture app screens [--app NAME] [--plan FILE] [--locale en-US] [--appearance light,dark]
  init      Create apps-factory.json and example metadata [--force]
  apps      List configured applications or preview a public submission with apps wall submit --app APP_ID
  detect    Discover a workspace, project or Swift package
  verify    Build and test [--isolate] [--preflight] [--skip-tests] [--skip-sim] [--ci]
  preflight Check local privacy files and metadata [--metadata FILE] [--strict]
  ship      Plan a release [--app NAME | --all] [--execute] [--testflight] [--wait] [--bump | --build N]
  clean     Remove completed run directories [--app NAME | --all]
  version   Show version
Run apps-factory COMMAND --help for options. Start with apps-factory doctor --dir .`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	runContext = ctx
	code := cli(os.Args[1:])
	cancel()
	os.Exit(code)
}
func emit(v any) { enc := json.NewEncoder(os.Stdout); enc.SetEscapeHTML(false); _ = enc.Encode(v) }
func cli(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return 0
	}
	cmd := args[0]
	if cmd == "auth" && len(args) > 1 && args[1] == "login" {
		args = args[1:]
	}
	wall := cmd == "apps" && len(args) >= 3 && args[1] == "wall" && args[2] == "submit"
	if wall {
		args = args[2:]
		cmd = "apps wall submit"
	}
	var confirm bool
	var so storeOptions
	so.Command = cmd
	var discover, provision bool
	var shots shotOptions
	var snapshotMode, frame bool
	remote := cmd == "auth" || cmd == "status" || cmd == "distribute" || cmd == "sync" || cmd == "submit" || cmd == "release"

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	var dir, app, platform, scheme, metadata, export, device, udid, runtime, key, issuer string
	var all, force, isolate, skipTests, skipSim, multi, pf, strict, ci, upload, execute, bump, noBump, release bool
	js := fs.Bool("json", false, "Machine-readable output")
	timeout := fs.Duration("timeout", commandTimeout, "Overall deadline (e.g. 15m)")
	if wall {
		fs.StringVar(&app, "app", "", "Numeric App Store ID")
		fs.BoolVar(&confirm, "confirm", false, "Submit a public GitHub issue via gh and confirm permission to feature this app")
	} else {
		fs.StringVar(&dir, "dir", ".", "Project or manifest directory")
	}
	if remote || cmd == "doctor" || cmd == "screenshots" || cmd == "verify" || cmd == "preflight" || cmd == "ship" || cmd == "clean" {
		fs.StringVar(&app, "app", "", "Manifest key")
		if !remote {
			fs.BoolVar(&all, "all", false, "All configured apps")
		}
	}
	if cmd == "verify" || cmd == "preflight" || cmd == "ship" {
		fs.StringVar(&metadata, "metadata", "", "Metadata relative to app")
		fs.BoolVar(&strict, "strict", false, "Require metadata and fail on preflight warnings")
	}
	if cmd == "screenshots" || cmd == "init" || cmd == "verify" || cmd == "ship" || cmd == "doctor" {
		fs.StringVar(&platform, "platform", "", "ios, tvos or macos")
	}
	if cmd == "screenshots" || cmd == "verify" || cmd == "ship" {
		fs.StringVar(&scheme, "scheme", "", "Shared Xcode scheme")
	}
	if remote && cmd != "auth" {
		fs.StringVar(&so.Version, "version", "", "Marketing version")
	}
	if cmd == "ship" || cmd == "distribute" || cmd == "submit" || cmd == "release" || cmd == "status" {
		fs.StringVar(&so.Build, "build", "", "Exact build number")
	}
	if cmd == "status" || cmd == "ship" {
		fs.BoolVar(&so.Wait, "wait", false, "Poll until processed, failed or timed out")
	}
	if cmd == "submit" || cmd == "release" || cmd == "distribute" || cmd == "sync" {
		fs.BoolVar(&so.Execute, "execute", false, "Perform the planned remote action")
	}
	switch cmd {
	case "sync":
		fs.StringVar(&metadata, "metadata", "", "Listing JSON relative to the app")
		fs.StringVar(&so.Locale, "locale", "en-US", "Metadata language")
		fs.StringVar(&so.Images, "screenshots", "", "Directory of locale folders containing PNGs")
	case "distribute":
		fs.StringVar(&so.Group, "group", "", "Exact TestFlight group name")
	case "init":
		fs.BoolVar(&discover, "discover", false, "Inspect projects recursively and generate a manifest")
		fs.BoolVar(&force, "force", false, "Replace config and metadata example")
	case "doctor":
		fs.BoolVar(&release, "release", false, "Check local signing, export plist and upload environment")
	case "verify", "screenshots":
		if cmd == "screenshots" {
			fs.BoolVar(&snapshotMode, "snapshot", false, "Run the trusted project’s fastlane/Snapfile for XCUITest screens")
			fs.BoolVar(&frame, "frame", false, "Use fastlane frameit on snapshot output")
			fs.StringVar(&shots.Plan, "plan", "", "Screen plan JSON relative to app")
			fs.StringVar(&shots.Locale, "locale", "en-US", "Comma-separated locales")
			fs.StringVar(&shots.Appearance, "appearance", "current", "current, light, dark or light,dark")
			fs.DurationVar(&shots.Delay, "delay", 2*time.Second, "Wait after launch or deep link")
			fs.BoolVar(&shots.Store, "store", false, "Check common Apple screenshot sizes")
			skipTests = true
		} else {
			fs.BoolVar(&isolate, "isolate", false, "Verify committed HEAD in a new Git worktree")
			fs.BoolVar(&skipTests, "skip-tests", false, "Build only")
			fs.BoolVar(&skipSim, "skip-sim", false, "Disable screenshot capture")

			fs.BoolVar(&ci, "ci", false, "Append GitHub step summary")
			fs.BoolVar(&pf, "preflight", false, "Include preflight checks")
		}
		fs.BoolVar(&multi, "all-devices", false, "Capture all matching simulators")
		fs.StringVar(&device, "device", "", "Exact simulator name")
		fs.StringVar(&udid, "udid", "", "Simulator identifier")
		fs.StringVar(&runtime, "os", "", "Simulator runtime version or latest")
	case "ship":
		fs.BoolVar(&upload, "testflight", false, "Alias for --upload")
		fs.BoolVar(&provision, "allow-provisioning-updates", false, "Allow Xcode to update signing resources")
		fs.StringVar(&export, "export-options", "", "Export plist relative to app")
		fs.BoolVar(&bump, "bump", false, "Override CURRENT_PROJECT_VERSION for this archive only")
		fs.BoolVar(&noBump, "no-bump", false, "Keep existing version (default)")
		fs.BoolVar(&upload, "upload", false, "Request App Store Connect upload")
		fs.BoolVar(&execute, "execute", false, "Execute the plan")
		fs.StringVar(&key, "api-key", "", "API key ID (prefer ASC_API_KEY_ID)")
		fs.StringVar(&issuer, "api-issuer", "", "Issuer ID (prefer ASC_API_ISSUER_ID)")
	}
	fail := func(e error) int {
		if *js {
			emit(map[string]any{"schema_version": "1.0", "success": false, "error": e.Error()})
		} else {
			fmt.Fprintln(os.Stderr, "error:", e)
		}
		return 1
	}
	if e := fs.Parse(args[1:]); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		for _, a := range args[1:] {
			if a == "--json" {
				*js = true
			}
		}
		return fail(e)
	}
	if fs.NArg() > 0 || *timeout <= 0 || platform != "" && !isValidPlatform(platform) || all && (app+scheme+platform+metadata != "") || bump && noBump || multi && skipSim {
		return fail(errors.New("unexpected or conflicting arguments; see --help"))
	}
	if remote && app == "" {
		return fail(errors.New("use --app with a manifest entry"))
	}
	if cmd == "ship" && (bump && so.Build != "" || all && so.Build != "") {
		return fail(errors.New("use --build for a single app without --bump"))
	}
	if cmd == "screenshots" {
		if frame && !snapshotMode {
			return fail(errors.New("--frame requires --snapshot"))
		}
		if snapshotMode && (shots.Plan != "" || multi || shots.Store || device+udid+runtime+scheme != "" || shots.Appearance != "current" || shots.Delay != 2*time.Second) {
			return fail(errors.New("set devices, scheme and appearance in the Snapfile when using --snapshot"))
		}
		if e := shots.validate(); e != nil {
			return fail(e)
		}
	}
	old := runContext
	ctx, cancel := context.WithTimeout(old, *timeout)
	runContext = ctx
	defer func() { cancel(); runContext = old }()
	if wall {
		if err := submitWall(app, confirm, *js); err != nil {
			return fail(err)
		}
		return 0
	}
	root, e := filepath.Abs(dir)
	if e != nil {
		return fail(e)
	}
	switch cmd {
	case "version", "--version":
		if *js {
			emit(map[string]string{"version": version})
		} else {
			fmt.Println("apps-factory v" + version)
		}
		return 0
	case "init":
		var found *FactoryConfig
		if discover {
			cfg, e := discoverApps(root, platform)
			if e != nil {
				return fail(e)
			}
			found = &cfg
		}
		path, e := initialize(root, force, found)
		if e != nil {
			return fail(e)
		}
		if *js {
			emit(map[string]string{"manifest": path})
		} else {
			fmt.Println("Created", path, "and metadata.example.json. Edit app directories and schemes before --all.")
		}
		return 0
	case "agents":
		path := filepath.Join(root, "AGENTS.md")
		if e := writeNew(path, []byte(agentTemplate)); e != nil {
			return fail(e)
		}
		if *js {
			emit(map[string]string{"path": path})
		} else {
			fmt.Println("Created", path)
		}
		return 0
	case "detect":
		info, e := DetectProject(root)
		if e != nil {
			return fail(e)
		}
		if *js {
			emit(info)
		} else {
			fmt.Println(info.Kind, info.Path, info.Schemes)
			fmt.Printf("iOS simulators %d · tvOS simulators %d %s\n", len(info.IOSSims), len(info.TVOSSims), info.SimError)
		}
		if info.Kind == "none" {
			return 1
		}
		return 0
	case "apps", "doctor", "screenshots", "auth", "status", "sync", "distribute", "submit", "release", "verify", "preflight", "ship", "clean":
	default:
		return fail(fmt.Errorf("unknown command %q", cmd))
	}
	names := []string{app}
	cfg := &FactoryConfig{}
	if app != "" || all || cmd == "apps" {
		cfg, e = LoadFactoryConfig(root)
		if e != nil {
			return fail(e)
		}
		if cfg == nil || len(cfg.Apps) == 0 {
			return fail(errors.New("no configured apps; run apps-factory init"))
		}
		if all || cmd == "apps" {
			names = cfg.SortedAppNames()
		}
		for _, n := range names {
			if _, ok := cfg.Apps[n]; !ok || strings.TrimSpace(n) == "" {
				return fail(fmt.Errorf("invalid app %q", n))
			}
		}
	}
	if cmd == "apps" {
		if *js {
			emit(cfg)
		} else {
			for _, n := range names {
				a := cfg.Apps[n]
				fmt.Println(n, a.Platform, a.Scheme, a.Dir)
			}
		}
		return 0
	}
	// Check every selected plan first so an invalid later app cannot start a partial batch.
	if cmd == "ship" && all && execute {
		for _, name := range names {
			a := cfg.Apps[name]
			if upload && (a.TeamID == "" || a.BundleID == "") {
				return fail(fmt.Errorf("%s needs bundle_id and team_id before batch upload", name))
			}
			if _, e := RunShip(ShipOptions{Dir: ResolveAppPath(root, a.Dir), Platform: a.Platform, Scheme: a.Scheme, ExportOptions: a.ExportOptions, Upload: upload, NoBump: !bump, Wait: so.Wait}); e != nil {
				return fail(fmt.Errorf("invalid batch entry %s: %w", name, e))
			}
		}
	}
	var results []any
	status := 0
	for _, n := range names {
		if cmd == "ship" && status != 0 {
			break
		}
		a := cfg.Apps[n]
		a.Dir = ResolveAppPath(root, a.Dir)
		if platform != "" {
			a.Platform = platform
		}
		if scheme != "" {
			a.Scheme = scheme
		}
		if metadata != "" {
			a.Metadata = metadata
		}
		if export != "" {
			a.ExportOptions = export
		}
		if !*js && n != "" && !remote {
			fmt.Println("App", n)
		}
		switch cmd {
		case "doctor":
			if a.Platform == "" {
				a.Platform = "ios"
			}
			issues := validateDoctor(a.Dir, a.Platform, release, a.ExportOptions)
			if !isValidPlatform(a.Platform) {
				issues["platform"] = "invalid platform"
			}
			if release && n != "" && (a.BundleID == "" || a.TeamID == "") {
				issues["identity"] = "set bundle_id and team_id"
			}
			results = append(results, map[string]any{"app": n, "success": len(issues) == 0, "issues": issues})
			if len(issues) > 0 {
				status = 1
			}
			if !*js {
				if len(issues) == 0 {
					fmt.Println("PASS — local prerequisites available")
				} else {
					for k, v := range issues {
						fmt.Println(k, v)
					}
				}
			}
		case "auth", "status", "distribute", "sync", "submit", "release":
			r, e := storeAction(a, so)
			if e != nil {
				return fail(e)
			}
			emit(r)
			return 0
		case "clean":
			if e := CleanArtifacts(a.Dir); e != nil {
				return fail(e)
			}
			results = append(results, map[string]any{"dir": a.Dir, "success": true})
			if !*js {
				fmt.Println("Cleaned completed runs in", a.Dir)
			}
		case "preflight":
			r := preflight(a.Dir, a.Metadata, a.PrivacyURL, strict)
			r.App = n
			results = append(results, r)
			if !*js {
				PrintPreflightSummary(r)
			}
			if !r.Passed {
				status = 1
			}
		case "verify", "screenshots":
			if cmd == "screenshots" && a.Platform == "macos" {
				return fail(errors.New("screenshots needs an iOS or tvOS simulator"))
			}
			if snapshotMode {
				locale := ""
				fs.Visit(func(f *flag.Flag) {
					if f.Name == "locale" {
						locale = shots.Locale
					}
				})
				r, e := snapshot(a, locale, frame)
				if e != nil {
					return fail(e)
				}
				results = append(results, r)
				if !*js {
					fmt.Println("Screenshots in", r["artifacts"])
				}
				continue
			}
			r, _ := RunVerify(VerifyOptions{
				Shots: shots, App: n, Dir: a.Dir, Platform: a.Platform, Scheme: a.Scheme, BundleID: a.BundleID,
				Metadata: a.Metadata, PrivacyURL: a.PrivacyURL, Strict: strict, Preflight: pf || metadata != "",
				SkipTests: skipTests, SkipSim: skipSim, Isolate: isolate, AllDevices: multi,
				CIMode: ci, Device: device, UDID: udid, OS: runtime,
			})
			results = append(results, r)
			if !*js {
				PrintHumanSummary(r)
			}
			if !r.Success {
				status = 1
			}
		case "ship":
			plan, e := RunShip(ShipOptions{
				Dir: a.Dir, Platform: a.Platform, Scheme: a.Scheme, BundleID: a.BundleID, TeamID: a.TeamID,
				MetadataFile: a.Metadata, PrivacyURL: a.PrivacyURL, ExportOptions: a.ExportOptions,
				Wait: so.Wait, Number: so.Build, Provision: provision, Strict: strict, Upload: upload, Execute: execute, NoBump: !bump, APIKey: key, APIIssuer: issuer,
			})
			plan.App = n
			if e != nil {
				plan.Success = false
				plan.Error = e.Error()
				if !*js {
					fmt.Fprintln(os.Stderr, e)
				}
				results = append(results, plan)
				status = 1
				break
			}
			results = append(results, plan)
			if !*js {
				fmt.Printf("ship %s %s (dry run = %v)\n", plan.Scheme, plan.Platform, plan.DryRun)
				for _, s := range plan.Steps {
					fmt.Println(s)
				}
				if plan.Uploaded {
					fmt.Printf("Uploaded %s (%s). Confirm processing in App Store Connect.\n", plan.Version, plan.Number)
					if plan.Processing != "" {
						fmt.Println("Processing state", plan.Processing)
					}
				}
				if plan.Archive != "" {
					fmt.Println(plan.Archive)
				}
			}
		}
	}
	if *js {
		if all {
			emit(results)
		} else {
			emit(results[0])
		}
	}
	return status
}
