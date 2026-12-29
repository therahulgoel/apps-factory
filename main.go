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
)

const version = "1.0.0"
const usage = `apps-factory • local Apple app verification
  doctor    Check tools and simulator availability [--release]
  init      Create apps-factory.json and example metadata [--force]
  apps      List configured applications
  detect    Discover a workspace, project or Swift package
  verify    Build and test [--isolate] [--preflight] [--skip-tests] [--skip-sim] [--ci]
  preflight Check local privacy files and metadata [--metadata FILE] [--strict]
  ship      Plan a release [--execute] [--export-options FILE] [--upload] [--bump]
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
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	var dir, app, platform, scheme, metadata, export, device, udid, runtime, key, issuer string
	var all, force, isolate, skipTests, skipSim, multi, pf, strict, ci, upload, execute, bump, noBump, release bool
	js := fs.Bool("json", false, "Machine-readable output")
	timeout := fs.Duration("timeout", commandTimeout, "Overall deadline (e.g. 15m)")
	fs.StringVar(&dir, "dir", ".", "Project or manifest directory")
	if cmd == "verify" || cmd == "preflight" || cmd == "ship" || cmd == "clean" {
		fs.StringVar(&app, "app", "", "Manifest key")
		if cmd != "ship" {
			fs.BoolVar(&all, "all", false, "All configured apps")
		}
	}
	if cmd == "verify" || cmd == "preflight" || cmd == "ship" {
		fs.StringVar(&metadata, "metadata", "", "Metadata relative to app")
		fs.BoolVar(&strict, "strict", false, "Require metadata and fail on preflight warnings")
	}
	if cmd == "verify" || cmd == "ship" || cmd == "doctor" {
		fs.StringVar(&platform, "platform", "", "ios, tvos or macos")
	}
	if cmd == "verify" || cmd == "ship" {
		fs.StringVar(&scheme, "scheme", "", "Shared Xcode scheme")
	}
	switch cmd {
	case "init":
		fs.BoolVar(&force, "force", false, "Replace config and metadata example")
	case "doctor":
		fs.BoolVar(&release, "release", false, "Check local signing, export plist and upload environment")
	case "verify":
		fs.BoolVar(&isolate, "isolate", false, "Verify committed HEAD in a new Git worktree")
		fs.BoolVar(&skipTests, "skip-tests", false, "Build only")
		fs.BoolVar(&skipSim, "skip-sim", false, "Disable screenshot capture")
		fs.BoolVar(&multi, "all-devices", false, "Capture all matching simulators")
		fs.BoolVar(&ci, "ci", false, "Append GitHub step summary")
		fs.BoolVar(&pf, "preflight", false, "Include preflight checks")
		fs.StringVar(&device, "device", "", "Exact simulator name")
		fs.StringVar(&udid, "udid", "", "Simulator identifier")
		fs.StringVar(&runtime, "os", "", "Simulator runtime version or latest")
	case "ship":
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
	old := runContext
	ctx, cancel := context.WithTimeout(old, *timeout)
	runContext = ctx
	defer func() { cancel(); runContext = old }()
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
		path, e := InitFactoryFiles(root, force)
		if e != nil {
			return fail(e)
		}
		if *js {
			emit(map[string]string{"manifest": path})
		} else {
			fmt.Println("Created", path, "and metadata.example.json. Edit app directories and schemes before --all.")
		}
		return 0
	case "doctor":
		if platform == "" {
			platform = "ios"
		}
		issues := validateDoctor(root, platform, release)
		if *js {
			emit(map[string]any{"success": len(issues) == 0, "issues": issues})
		} else if len(issues) == 0 {
			fmt.Println("PASS — tools and project available")
		} else {
			for k, v := range issues {
				fmt.Println(k, v)
			}
		}
		if len(issues) > 0 {
			return 1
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
	case "apps", "verify", "preflight", "ship", "clean":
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
	var results []any
	status := 0
	for _, n := range names {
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
		if !*js && n != "" {
			fmt.Println("App", n)
		}
		switch cmd {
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
		case "verify":
			r, _ := RunVerify(VerifyOptions{
				App: n, Dir: a.Dir, Platform: a.Platform, Scheme: a.Scheme, BundleID: a.BundleID,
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
				Strict: strict, Upload: upload, Execute: execute, NoBump: !bump, APIKey: key, APIIssuer: issuer,
			})
			if e != nil {
				return fail(e)
			}
			results = append(results, plan)
			if !*js {
				fmt.Printf("ship %s %s (dry run = %v)\n", plan.Scheme, plan.Platform, plan.DryRun)
				for _, s := range plan.Steps {
					fmt.Println(s)
				}
				if plan.Uploaded {
					fmt.Println("Uploaded. Confirm processing in App Store Connect.")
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
