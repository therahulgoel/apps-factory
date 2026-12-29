package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ShipOptions configures a TestFlight / App Store release run (dry-run by default).
type ShipOptions struct {
	BundleID, TeamID string
	Wait, Provision  bool
	Number           string
	Strict           bool
	Dir              string
	Platform         string
	Scheme           string
	MetadataFile     string
	PrivacyURL       string
	ExportOptions    string
	Upload           bool
	NoBump           bool
	APIKey           string
	APIIssuer        string
	Execute          bool
	JSONMode         bool
}

// ShipPlan summarizes the gated verify -> preflight -> bump -> archive -> export -> upload flow.
type ShipPlan struct {
	App        string   `json:"app,omitempty"`
	Number     string   `json:"build,omitempty"`
	Version    string   `json:"version,omitempty"`
	Processing string   `json:"processing_state,omitempty"`
	Schema     string   `json:"schema_version"`
	Error      string   `json:"error,omitempty"`
	Dir        string   `json:"dir"`
	Platform   string   `json:"platform"`
	Scheme     string   `json:"scheme"`
	DryRun     bool     `json:"dry_run"`
	Steps      []string `json:"steps"`
	Archive    string   `json:"archive_path,omitempty"`
	ExportPath string   `json:"export_path,omitempty"`
	Uploaded   bool     `json:"uploaded"`
	Success    bool     `json:"success"`
}

// BuildArchiveArgs builds exact xcodebuild archive arguments for workspace/project targets.
func BuildArchiveArgs(info ProjectInfo, platform, scheme, archivePath string) []string {
	flag := "-project"
	if info.Kind == "workspace" {
		flag = "-workspace"
	}
	return []string{
		flag, info.Path,
		"-scheme", scheme,
		"-destination", xcodeArchiveDestination(platform),
		"-archivePath", archivePath,
		"archive",
	}
}

// RunShip never edits source files. Xcode exports locally unless upload is explicitly requested.
func RunShip(o ShipOptions) (p ShipPlan, err error) {
	if o.Platform == "" {
		o.Platform = "ios"
	}
	p = ShipPlan{Schema: "1.0", DryRun: !o.Execute, Platform: o.Platform, Scheme: o.Scheme}
	if !isValidPlatform(o.Platform) {
		return p, errors.New("invalid platform")
	}
	info, e := DetectProject(o.Dir)
	if e != nil {
		return p, e
	}
	if info.Kind != "workspace" && info.Kind != "xcodeproj" {
		return p, errors.New("ship requires an Xcode project or workspace")
	}
	root := info.RootDir
	p.Dir = root
	if p.Scheme == "" && len(info.Schemes) == 1 {
		p.Scheme = info.Schemes[0]
	}
	if p.Scheme == "" || !slices.Contains(info.Schemes, p.Scheme) {
		return p, fmt.Errorf("choose a shared --scheme from %v", info.Schemes)
	}
	plist := ResolveAppPath(root, "ExportOptions.plist")
	if o.ExportOptions != "" {
		plist = ResolveAppPath(root, o.ExportOptions)
	}
	_, statErr := os.Stat(plist)
	export := o.ExportOptions != "" || o.Upload || !os.IsNotExist(statErr)
	var options map[string]any
	if export {
		options, e = readPlist(plist)
		if e != nil {
			return p, fmt.Errorf("export options %s: %w", plist, e)
		}
		if method, _ := options["method"].(string); method == "" {
			return p, errors.New("export options require method")
		}
		if d := options["destination"]; d != nil && d != "export" && !(d == "upload" && o.Upload) {
			return p, errors.New("unexpected export destination; upload requires --upload")
		}
	}
	if o.Upload {
		if o.BundleID == "" || o.TeamID == "" {
			return p, errors.New("upload requires manifest bundle_id and team_id")
		}
		if options["method"] != "app-store-connect" && options["method"] != "app-store" {
			return p, errors.New("upload requires an App Store Connect export method")
		}
	}
	p.Steps = []string{"Check Release build settings and signing team"}
	if o.Upload {
		p.Steps = append(p.Steps, "Validate API access and check uploaded build numbers")
	}
	p.Steps = append(p.Steps, "Verify build and tests", "Run offline preflight")
	if !o.NoBump {
		p.Steps = append(p.Steps, "Increment CURRENT_PROJECT_VERSION on this archive only")
	}
	p.Steps = append(p.Steps, "Archive "+p.Scheme+" for "+o.Platform)
	if o.Upload {
		p.Steps = append(p.Steps, "Upload via Xcode using "+plist)
	} else if export {
		p.Steps = append(p.Steps, "Export locally using "+plist)
	}
	if o.Number != "" {
		if !buildPattern.MatchString(o.Number) || !o.NoBump {
			return p, errors.New("choose a numeric --build or --bump")
		}
		p.Steps = append(p.Steps, "Use archive build "+o.Number)
	}
	if o.Wait && !o.Upload {
		return p, errors.New("--wait requires --upload")
	}
	if o.Wait {
		p.Steps = append(p.Steps, "Wait for Apple processing")
	}
	if o.Provision {
		p.Steps = append(p.Steps, "Allow Xcode provisioning updates")
	}
	if !o.Execute {
		p.Success = true
		return p, nil
	}
	var auth []string
	var client *connectClient
	if o.Upload {
		client, e = credentials(o.APIKey, o.APIIssuer)
		if e != nil {
			return p, e
		}
		auth = []string{"-authenticationKeyPath", client.path, "-authenticationKeyID", client.keyID, "-authenticationKeyIssuerID", client.issuer}
	}
	if _, e := output(root, "git", "rev-parse", "--show-toplevel"); e == nil {
		b, e := output(root, "git", "status", "--porcelain", "--untracked-files=normal", "--", ".", ":(exclude).apps-factory")
		if e != nil {
			return p, e
		}
		if len(b) > 0 {
			return p, errors.New("commit or stash app changes before shipping")
		}
	} else if o.Upload {
		return p, errors.New("upload requires a clean Git checkout")
	}
	args := BuildArchiveArgs(info, o.Platform, p.Scheme, "")
	rows, e := settingsFor(root, append(args[:6:6], "-configuration", "Release", "-showBuildSettings", "-json"))
	if e != nil {
		return p, e
	}
	var settings map[string]string
	for _, row := range rows {
		if row["PRODUCT_TYPE"] == "com.apple.product-type.application" {
			if settings != nil {
				return p, errors.New("multiple application targets in scheme")
			}
			settings = row
		}
	}
	id, team := settings["PRODUCT_BUNDLE_IDENTIFIER"], settings["DEVELOPMENT_TEAM"]
	if id == "" || team == "" || o.BundleID != "" && id != o.BundleID || o.TeamID != "" && team != o.TeamID || options["teamID"] != nil && options["teamID"] != team {
		return p, errors.New("missing or mismatched Release bundle identifier or team")
	}
	p.Version = settings["MARKETING_VERSION"]
	p.Number = settings["CURRENT_PROJECT_VERSION"]
	if o.Number != "" {
		p.Number = o.Number
	}
	var existing []appleBuild
	if o.Upload {
		if p.Version == "" || p.Number == "" {
			return p, errors.New("set MARKETING_VERSION and CURRENT_PROJECT_VERSION before uploading")
		}
		if e = client.selectApp(AppConfig{Platform: o.Platform, BundleID: id}); e != nil {
			return p, e
		}
		existing, e = client.builds("", "", false)
		if e != nil {
			return p, e
		}
	}
	if !o.NoBump {
		n, e := strconv.ParseUint(p.Number, 10, 31)
		if e != nil {
			return p, errors.New("--bump requires integer CURRENT_PROJECT_VERSION")
		}
		for _, b := range existing {
			v, e := strconv.ParseUint(b.Number, 10, 31)
			if e != nil {
				return p, errors.New("noninteger build history. Choose --build explicitly")
			}
			if v > n {
				n = v
			}
		}
		p.Number = strconv.FormatUint(n+1, 10)
	}
	if o.Upload {
		for _, b := range existing {
			if b.Number == p.Number && (b.Version == p.Version || o.Platform == "macos") {
				return p, fmt.Errorf("build %s already uploaded. Use --bump or --build", p.Number)
			}
		}
	}
	versionOverride := ""
	if !o.NoBump || o.Number != "" {
		versionOverride = p.Number
	}
	report, e := RunVerify(VerifyOptions{Dir: root, Platform: o.Platform, Scheme: p.Scheme, SkipSim: true, Preflight: true, Strict: o.Strict, Metadata: o.MetadataFile, PrivacyURL: o.PrivacyURL})
	if e != nil {
		return p, e
	}
	if !report.Success {
		return p, fmt.Errorf("verification or preflight failed; see %s", report.Artifacts)
	}
	art, e := runDir(root)
	if e != nil {
		return p, e
	}
	defer os.Remove(filepath.Join(art, "active"))
	defer func() {
		if err != nil {
			p.Error = err.Error()
		}
		data, _ := json.MarshalIndent(p, "", "  ")
		if e := os.WriteFile(filepath.Join(art, "ship-plan.json"), data, 0600); e != nil {
			if p.Uploaded {
				e = fmt.Errorf("upload completed, do not retry: %w", e)
			}
			err = errors.Join(err, e)
		}
	}()
	log := filepath.Join(art, "ship.log")
	p.Archive = filepath.Join(art, "App.xcarchive")
	args = BuildArchiveArgs(info, o.Platform, p.Scheme, p.Archive)
	args = append(args, "-configuration", "Release", "-derivedDataPath", filepath.Join(art, "DerivedData"))
	if o.Provision {
		args = append(args, "-allowProvisioningUpdates")
		args = append(args, auth...)
	}
	if versionOverride != "" {
		args = append(args, "CURRENT_PROJECT_VERSION="+versionOverride)
	}
	if e = runLogged(root, log, "xcodebuild", args...); e != nil {
		return p, e
	}
	// Archive metadata includes a date, which cannot be converted to JSON.
	rawProps, e := output(root, "/usr/bin/plutil", "-extract", "ApplicationProperties", "json", "-o", "-", "--", filepath.Join(p.Archive, "Info.plist"))
	if e != nil {
		return p, e
	}
	var props map[string]any
	if e = json.Unmarshal(rawProps, &props); e != nil {
		return p, e
	}
	if props["CFBundleIdentifier"] != id || props["Team"] != team || (versionOverride != "" || o.Upload) && props["CFBundleVersion"] != p.Number || o.Upload && props["CFBundleShortVersionString"] != p.Version {
		return p, errors.New("archive identity, team or version mismatch")
	}
	if export {
		options["destination"] = "export"
		if o.Upload {
			options["destination"] = "upload"
		}
		options["manageAppVersionAndBuildNumber"] = false
		raw, e := json.Marshal(options)
		if e != nil {
			return p, e
		}
		temp := filepath.Join(art, "options.json")
		if e = os.WriteFile(temp, raw, 0600); e != nil {
			return p, e
		}
		copyPath := filepath.Join(art, "ExportOptions.plist")
		if _, e = output(root, "/usr/bin/plutil", "-convert", "xml1", "-o", copyPath, temp); e != nil {
			return p, e
		}
		p.ExportPath = filepath.Join(art, "export")
		args = []string{"-exportArchive", "-archivePath", p.Archive, "-exportOptionsPlist", copyPath, "-exportPath", p.ExportPath}
		if o.Provision {
			args = append(args, "-allowProvisioningUpdates")
		}
		if e = runLogged(root, log, "xcodebuild", append(args, auth...)...); e != nil {
			return p, e
		}
		if !o.Upload {
			entries, e := os.ReadDir(p.ExportPath)
			if e != nil {
				return p, e
			}
			count := 0
			for _, v := range entries {
				if o.Platform == "macos" && (strings.HasSuffix(v.Name(), ".pkg") || strings.HasSuffix(v.Name(), ".app")) || o.Platform != "macos" && !v.IsDir() && strings.HasSuffix(v.Name(), ".ipa") {
					count++
				}
			}
			if count != 1 {
				return p, errors.New("expected one exported application")
			}
		}
		p.Uploaded = o.Upload
		if o.Upload && o.Wait {
			b, e := client.status(p.Version, p.Number, true)
			p.Processing = b.State
			if e != nil {
				return p, fmt.Errorf("uploaded %s (%s), do not retry upload. Check status: %w", p.Version, p.Number, e)
			}
		}
	}
	p.Success = true
	return p, nil
}
