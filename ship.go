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
	p.Steps = []string{"Verify build and tests", "Run offline preflight", "Check Release build settings and signing team"}
	if !o.NoBump {
		p.Steps = append(p.Steps, "Increment CURRENT_PROJECT_VERSION on this archive only")
	}
	p.Steps = append(p.Steps, "Archive "+p.Scheme+" for "+o.Platform)
	if o.Upload {
		p.Steps = append(p.Steps, "Upload via Xcode using "+plist)
	} else if export {
		p.Steps = append(p.Steps, "Export locally using "+plist)
	}
	if !o.Execute {
		p.Success = true
		return p, nil
	}
	var auth []string
	if o.Upload {
		if options["method"] != "app-store-connect" && options["method"] != "app-store" {
			return p, errors.New("upload requires an App Store Connect export method")
		}
		if o.APIKey == "" {
			o.APIKey = os.Getenv("ASC_API_KEY_ID")
		}
		if o.APIIssuer == "" {
			o.APIIssuer = os.Getenv("ASC_API_ISSUER_ID")
		}
		path := os.Getenv("ASC_API_KEY_PATH")
		if o.APIKey == "" || o.APIIssuer == "" || !filepath.IsAbs(path) {
			return p, errors.New("upload requires ASC_API_KEY_ID, ASC_API_ISSUER_ID and absolute ASC_API_KEY_PATH")
		}
		if st, e := os.Stat(path); e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return p, errors.New("missing or empty private key file")
		}
		auth = []string{"-authenticationKeyPath", path, "-authenticationKeyID", o.APIKey, "-authenticationKeyIssuerID", o.APIIssuer}
		if o.BundleID == "" || o.TeamID == "" {
			return p, errors.New("upload requires manifest bundle_id and team_id")
		}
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
	b, e := output(root, "xcodebuild", append(args[:6:6], "-configuration", "Release", "-showBuildSettings", "-json")...)
	if e != nil {
		return p, e
	}
	var rows []struct {
		Settings map[string]string `json:"buildSettings"`
	}
	if e = json.Unmarshal(b, &rows); e != nil {
		return p, e
	}
	var settings map[string]string
	for _, row := range rows {
		if row.Settings["PRODUCT_TYPE"] == "com.apple.product-type.application" {
			if settings != nil {
				return p, errors.New("multiple application targets in scheme")
			}
			settings = row.Settings
		}
	}
	id, team := settings["PRODUCT_BUNDLE_IDENTIFIER"], settings["DEVELOPMENT_TEAM"]
	if id == "" || team == "" || o.BundleID != "" && id != o.BundleID || o.TeamID != "" && team != o.TeamID || options["teamID"] != nil && options["teamID"] != team {
		return p, errors.New("missing or mismatched Release bundle identifier or team")
	}
	var versionOverride string
	if !o.NoBump {
		n, e := strconv.ParseUint(settings["CURRENT_PROJECT_VERSION"], 10, 31)
		if e != nil {
			return p, errors.New("--bump requires integer CURRENT_PROJECT_VERSION")
		}
		versionOverride = strconv.FormatUint(n+1, 10)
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
	if props["CFBundleIdentifier"] != id || props["Team"] != team || versionOverride != "" && props["CFBundleVersion"] != versionOverride {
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
	}
	p.Success = true
	return p, nil
}
