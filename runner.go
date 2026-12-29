package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ProjectInfo holds auto-detected Xcode / SPM project metadata.
type ProjectInfo struct {
	SimError string   `json:"simulator_error,omitempty"`
	RootDir  string   `json:"root_dir"`
	Kind     string   `json:"kind"` // "workspace", "xcodeproj", "spm", or "none"
	Path     string   `json:"path"`
	Schemes  []string `json:"schemes"`
	IOSSims  []Sim    `json:"ios_simulators"`
	TVOSSims []Sim    `json:"tvos_simulators"`
}

// Sim represents an available iOS or tvOS Simulator from xcrun simctl.
type Sim struct {
	Name    string `json:"name"`
	UDID    string `json:"udid"`
	State   string `json:"state"`
	Runtime string `json:"runtime"`
}

// VerifyOptions configures a verify run.
type VerifyOptions struct {
	Shots                                                 shotOptions
	App, Device, UDID, OS, Metadata, PrivacyURL, BundleID string
	Preflight, Strict                                     bool
	Dir                                                   string
	Platform                                              string // "ios", "tvos", or "macos"
	Scheme                                                string
	Isolate                                               bool
	SkipTests                                             bool
	SkipSim                                               bool
	AllDevices                                            bool
	JSONMode                                              bool
	CIMode                                                bool
}

// VerifyReport is the structured result emitted to stdout (--json) and report.json.
type VerifyReport struct {
	Schema          string           `json:"schema_version"`
	App             string           `json:"app,omitempty"`
	Artifacts       string           `json:"artifacts,omitempty"`
	Error           string           `json:"error,omitempty"`
	Preflight       *PreflightReport `json:"preflight,omitempty"`
	Tests           string           `json:"tests"`
	Timestamp       string           `json:"timestamp"`
	Platform        string           `json:"platform"`
	ProjectKind     string           `json:"project_kind"`
	ProjectPath     string           `json:"project_path"`
	Scheme          string           `json:"scheme"`
	Isolated        bool             `json:"isolated"`
	BuildOK         bool             `json:"build_ok"`
	TestsRan        bool             `json:"tests_ran"`
	TestsOK         bool             `json:"tests_ok"`
	SimulatorName   string           `json:"simulator_name,omitempty"`
	ScreenshotPath  string           `json:"screenshot_path,omitempty"`
	ScreenshotPaths []string         `json:"screenshot_paths,omitempty"`
	DurationSec     float64          `json:"duration_sec"`
	Parsed          ParsedLog        `json:"parsed"`
	Success         bool             `json:"success"`
}

// DetectProject discovers .xcworkspace, .xcodeproj, or Package.swift and available simulators.
func DetectProject(dir string) (ProjectInfo, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return ProjectInfo{}, err
	}
	info := ProjectInfo{
		RootDir: absDir,
		Kind:    "none",
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		return info, err
	}
	var names []string
	counts := map[string]int{}
	for _, e := range entries {
		counts[filepath.Ext(e.Name())]++
		names = append(names, e.Name())
	}
	if counts[".xcworkspace"] > 1 || counts[".xcworkspace"] == 0 && counts[".xcodeproj"] > 1 {
		return info, errors.New("multiple Xcode containers found; select a directory with a single project or workspace")
	}
	sort.Strings(names)

	for _, name := range names {
		if strings.HasSuffix(name, ".xcworkspace") {
			info.Kind = "workspace"
			info.Path = filepath.Join(absDir, name)
			break
		}
	}
	if info.Kind == "none" {
		for _, name := range names {
			if strings.HasSuffix(name, ".xcodeproj") {
				info.Kind = "xcodeproj"
				info.Path = filepath.Join(absDir, name)
				break
			}
		}
	}
	if info.Kind == "none" {
		pkg := filepath.Join(absDir, "Package.swift")
		if _, statErr := os.Stat(pkg); statErr == nil {
			info.Kind = "spm"
			info.Path = pkg
		}
	}

	if info.Kind == "workspace" || info.Kind == "xcodeproj" {
		info.Schemes, err = listXcodeSchemes(info.Kind, info.Path)
		if err != nil {
			return info, err
		}
	}
	if info.Kind != "spm" {
		info.IOSSims, info.TVOSSims, err = listSimulators()
		if err != nil {
			info.SimError = err.Error()
		}
	}
	return info, nil
}

func listXcodeSchemes(kind, path string) ([]string, error) {
	flag := "-project"
	if kind == "workspace" {
		flag = "-workspace"
	}
	out, err := output(filepath.Dir(path), "xcodebuild", "-list", "-json", flag, path)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Project struct {
			Schemes []string `json:"schemes"`
		} `json:"project"`
		Workspace struct {
			Schemes []string `json:"schemes"`
		} `json:"workspace"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, err
	}
	if kind == "workspace" {
		return parsed.Workspace.Schemes, nil
	}
	return parsed.Project.Schemes, nil
}

func listSimulators() (ios []Sim, tvos []Sim, failure error) {
	out, err := output("", "xcrun", "simctl", "list", "devices", "available", "-j")
	if err != nil {
		return nil, nil, err
	}
	var payload struct {
		Devices map[string][]struct {
			Name  string `json:"name"`
			UDID  string `json:"udid"`
			State string `json:"state"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, nil, err
	}
	for runtime, list := range payload.Devices {
		lower := strings.ToLower(runtime)
		for _, d := range list {
			s := Sim{Name: d.Name, UDID: d.UDID, State: d.State, Runtime: runtime}
			if strings.Contains(lower, "tvos") {
				tvos = append(tvos, s)
			} else if strings.Contains(lower, "ios") {
				ios = append(ios, s)
			}
		}
	}
	sort.Slice(ios, func(i, j int) bool { return newer(ios[i], ios[j]) })
	sort.Slice(tvos, func(i, j int) bool { return newer(tvos[i], tvos[j]) })
	return ios, tvos, nil
}

func xcodePlatformName(platform string) string {
	switch platform {
	case "ios":
		return "iOS"
	case "tvos":
		return "tvOS"
	case "macos":
		return "macOS"
	default:
		return "iOS"
	}
}

func xcodeDestination(platform string, sim *Sim) string {
	if platform == "macos" {
		return "platform=macOS"
	}
	name := xcodePlatformName(platform)
	if sim != nil && sim.UDID != "" {
		return fmt.Sprintf("platform=%s Simulator,id=%s", name, sim.UDID)
	}
	return fmt.Sprintf("generic/platform=%s Simulator", name)
}

func xcodeArchiveDestination(platform string) string {
	return "generic/platform=" + xcodePlatformName(platform)
}

func isValidPlatform(platform string) bool {
	return platform == "ios" || platform == "tvos" || platform == "macos"
}

func runtimeVersion(s Sim) string {
	_, v, _ := strings.Cut(filepath.Base(s.Runtime), "OS-")
	return strings.ReplaceAll(v, "-", ".")
}
func newer(a, b Sim) bool {
	if a.Runtime != b.Runtime {
		va, vb := strings.Split(runtimeVersion(a), "."), strings.Split(runtimeVersion(b), ".")
		for i := 0; i < len(va) && i < len(vb); i++ {
			x, _ := strconv.Atoi(va[i])
			y, _ := strconv.Atoi(vb[i])
			if x != y {
				return x > y
			}
		}
		if len(va) != len(vb) {
			return len(va) > len(vb)
		}
	}
	if a.Name != b.Name {
		return a.Name > b.Name
	}
	return a.UDID < b.UDID
}
func devices(info ProjectInfo, o VerifyOptions) ([]Sim, error) {
	if o.Platform == "macos" {
		if o.AllDevices || o.Device+o.UDID+o.OS != "" {
			return nil, errors.New("macOS does not use simulators")
		}
		return nil, nil
	}
	if o.Device != "" && o.UDID != "" {
		return nil, errors.New("choose --device or --udid")
	}
	list := info.IOSSims
	if o.Platform == "tvos" {
		list = info.TVOSSims
	}
	var result []Sim
	for _, s := range list {
		if o.Device != "" && o.Device != s.Name || o.UDID != "" && o.UDID != s.UDID || o.OS != "" && o.OS != "latest" && o.OS != runtimeVersion(s) {
			continue
		}
		if o.OS == "latest" && len(result) > 0 && s.Runtime != result[0].Runtime {
			break
		}
		result = append(result, s)
		if !o.AllDevices {
			break
		}
	}
	if len(result) == 0 && info.SimError != "" && (!o.SkipTests || !o.SkipSim) {
		return nil, fmt.Errorf("simulator discovery failed: %s", info.SimError)
	}
	if len(result) == 0 && (!o.SkipTests || !o.SkipSim || o.Device+o.UDID+o.OS != "" || o.AllDevices) {
		return nil, fmt.Errorf("no matching %s simulator. Run apps-factory doctor. %s", o.Platform, info.SimError)
	}
	return result, nil
}

func RunVerify(o VerifyOptions) (r VerifyReport, err error) {
	start := time.Now()
	r = VerifyReport{Schema: "1.0", App: o.App, Timestamp: start.UTC().Format(time.RFC3339), Tests: "skipped", Scheme: o.Scheme, Platform: o.Platform}
	if o.Platform == "" {
		o.Platform = "ios"
	}
	defer func() {
		r.DurationSec = time.Since(start).Seconds()
		if err != nil {
			r.Error = err.Error()
			r.Success = false
		}
		if r.Artifacts == "" && o.CIMode {
			err = errors.Join(err, appendSummary(RenderMarkdownReport(r)))
		}
		if r.Artifacts != "" {
			defer os.Remove(filepath.Join(r.Artifacts, "active"))
			if e := WriteReports(r.Artifacts, r, o.CIMode); e != nil {
				err = errors.Join(err, e)
				r.Error = err.Error()
				r.Success = false
				_ = WriteReports(r.Artifacts, r, false)
			}
		}
	}()
	if !isValidPlatform(o.Platform) {
		return r, errors.New("invalid platform")
	}
	root, e := filepath.Abs(o.Dir)
	if e != nil {
		return r, e
	}
	art, e := runDir(root)
	if e != nil {
		return r, e
	}
	r.Artifacts = art
	work := root
	if o.Isolate {
		wt, cleanup, e := checkout(root, art)
		if e != nil {
			return r, e
		}
		defer func() { err = errors.Join(err, cleanup()) }()
		work = wt
		r.Isolated = true
		if o.Metadata != "" && !filepath.IsAbs(o.Metadata) && !filepath.IsLocal(o.Metadata) {
			return r, errors.New("isolated metadata must be inside app directory")
		}
		if filepath.IsAbs(o.Metadata) {
			rel, e := filepath.Rel(root, o.Metadata)
			if e != nil || !filepath.IsLocal(rel) {
				return r, errors.New("isolated metadata must be inside app directory")
			}
			o.Metadata = rel
		}
	}
	info, e := DetectProject(work)
	if e != nil {
		return r, e
	}
	r.ProjectKind = info.Kind
	r.ProjectPath = filepath.Join(root, filepath.Base(info.Path))
	if info.Kind == "none" {
		return r, errors.New("no Xcode project, workspace or Package.swift found")
	}
	if info.Kind == "spm" && o.Shots.Locale != "" {
		return r, errors.New("screenshots requires an Xcode application")
	}
	if info.Kind == "spm" {
		if r.Platform != "" && r.Platform != "macos" {
			return r, errors.New("Swift packages run on the macOS host. Use --platform macos or an Xcode project")
		}
		o.Platform = "macos"
	}
	r.Platform = o.Platform
	sims, e := devices(info, o)
	if e != nil {
		return r, e
	}
	var sim *Sim
	if len(sims) > 0 {
		sim = &sims[0]
		r.SimulatorName = sim.Name
	}
	derived := filepath.Join(art, "DerivedData")
	log := filepath.Join(art, "raw.log")
	var args []string
	name := "xcodebuild"
	if info.Kind == "spm" {
		name = "swift"
		args = []string{"build"}
		if !o.SkipTests {
			args[0] = "test"
		}
		args = append(args, "--scratch-path", derived)
	} else {
		if r.Scheme == "" && len(info.Schemes) == 1 {
			r.Scheme = info.Schemes[0]
		}
		if r.Scheme == "" || !slices.Contains(info.Schemes, r.Scheme) {
			return r, fmt.Errorf("choose --scheme from %v", info.Schemes)
		}
		flag := "-project"
		if info.Kind == "workspace" {
			flag = "-workspace"
		}
		args = []string{flag, info.Path, "-scheme", r.Scheme, "-destination", xcodeDestination(o.Platform, sim), "-derivedDataPath", derived, "build"}
		if !o.SkipTests {
			args = append(args, "test")
		}
	}
	runErr := runLogged(work, log, name, args...)
	f, e := os.Open(log)
	if e != nil {
		return r, e
	}
	r.Parsed, e = parseLog(f)
	f.Close()
	if e != nil {
		return r, e
	}
	p := r.Parsed
	failedTest := p.FailedCount > 0 || p.TestFailedHint && len(p.Errors) == 0
	r.BuildOK = !p.BuildFailedHint && (runErr == nil || failedTest)
	r.TestsRan = !o.SkipTests && r.BuildOK
	if r.TestsRan {
		r.TestsOK = runErr == nil && !failedTest
		r.Tests = "failed"
		if r.TestsOK {
			r.Tests = "passed"
		}
	}
	r.Success = runErr == nil && r.BuildOK && !failedTest && !p.TestFailedHint
	if o.Preflight || o.Strict {
		targetPlist := ""
		if r.BuildOK && info.Kind != "spm" {
			if app, _, e := builtApp(derived, o.BundleID); e == nil {
				targetPlist = filepath.Join(app, "Info.plist")
				if o.Platform == "macos" {
					targetPlist = filepath.Join(app, "Contents", "Info.plist")
				}
			}
		}
		pf := scanPreflight(work, o.Metadata, o.PrivacyURL, o.Strict, targetPlist)
		pf.Dir = root
		pf.App = o.App
		r.Preflight = &pf
		r.Success = r.Success && pf.Passed
	}
	if runErr != nil {
		return r, runErr
	}
	if r.BuildOK && !o.SkipSim {
		for _, s := range sims {
			paths, e := capture(derived, art, s, o.BundleID, work, o.Shots)
			if e != nil {
				return r, e
			}
			r.ScreenshotPaths = append(r.ScreenshotPaths, paths...)
			if r.ScreenshotPath == "" {
				r.ScreenshotPath = paths[0]
			}
		}
	}
	return r, nil
}

func CleanArtifacts(dir string) error {
	root, e := filepath.Abs(dir)
	if e != nil {
		return e
	}
	base := filepath.Join(root, ".apps-factory")
	st, e := os.Lstat(base)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !st.IsDir() {
		return errors.New("refusing unsafe artifact directory")
	}
	entries, e := os.ReadDir(base)
	if e != nil {
		return e
	}
	for _, d := range entries {
		if !d.IsDir() || !strings.HasPrefix(d.Name(), "run-") {
			continue
		}
		path := filepath.Join(base, d.Name())
		marker, e := os.ReadFile(filepath.Join(path, ".owned"))
		if e != nil || string(marker) != "apps-factory-v1" {
			continue
		}
		if _, e := os.Lstat(filepath.Join(path, "active")); !os.IsNotExist(e) {
			continue
		}
		wt := filepath.Join(path, "worktree")
		if _, e := os.Lstat(wt); e == nil {
			if e = removeCheckout(root, wt); e != nil {
				return e
			}
		}
		if e = os.RemoveAll(path); e != nil {
			return e
		}
	}
	return nil
}
