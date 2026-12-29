package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// PreflightCheck represents a single App Store submission readiness check.
type PreflightCheck struct {
	Name     string `json:"name"`
	Severity string `json:"severity"` // "pass", "warning", "error"
	Detail   string `json:"detail"`
}

// PreflightReport summarizes offline App Store pre-flight validation.
type PreflightReport struct {
	App      string           `json:"app,omitempty"`
	Schema   string           `json:"schema_version"`
	Dir      string           `json:"dir"`
	Passed   bool             `json:"passed"`
	Errors   int              `json:"errors"`
	Warnings int              `json:"warnings"`
	Checks   []PreflightCheck `json:"checks"`
}

type metadataLimits struct {
	Title           string `json:"title"`
	Subtitle        string `json:"subtitle"`
	Keywords        string `json:"keywords"`
	PromotionalText string `json:"promotional_text"`
	Description     string `json:"description"`
	ReleaseNotes    string `json:"release_notes"`
	PrivacyURL      string `json:"privacy_url"`
}

// RunPreflight audits an iOS/tvOS/macOS project locally with zero ASC credentials required.
func RunPreflight(dir string, metadataFile string) PreflightReport {
	return RunPreflightWithDefaults(dir, metadataFile, "")
}

// RunPreflightWithDefaults runs offline App Store checks with an optional fallback privacy URL.
func RunPreflightWithDefaults(dir string, metadataFile string, defaultPrivacyURL string) PreflightReport {
	return preflight(dir, metadataFile, defaultPrivacyURL, false)
}
func validURL(raw string) bool {
	u, e := url.ParseRequestURI(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
func preflight(dir, metadataFile, defaultPrivacyURL string, strict bool) PreflightReport {
	return scanPreflight(dir, metadataFile, defaultPrivacyURL, strict, "")
}
func scanPreflight(dir, metadataFile, defaultPrivacyURL string, strict bool, targetPlist string) PreflightReport {
	rep := PreflightReport{Dir: dir, Schema: "1.0"}
	add := func(name, severity, detail string) {
		if strict && severity == "warning" {
			severity = "error"
		}
		rep.Checks = append(rep.Checks, PreflightCheck{Name: name, Severity: severity, Detail: detail})
		if severity == "error" {
			rep.Errors++
		} else if severity == "warning" {
			rep.Warnings++
		}
	}

	// 1. Scan Info.plist, PrivacyInfo.xcprivacy & Swift source patterns
	if st, e := os.Stat(dir); e != nil || !st.IsDir() {
		add("directory", "error", "Cannot open project directory: "+dir)
		return rep
	}
	var plistContents []map[string]any
	var hasPrivacyManifest, hasSource bool
	var usesCamera, usesMic, usesLocation, usesATT, usesFreeTrial, usesDisplayPrice bool
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if runContext.Err() != nil {
			return runContext.Err()
		}
		if d.IsDir() {
			if strings.HasSuffix(d.Name(), ".xcodeproj") {
				hasSource = true
			}
			base := d.Name()
			if base == ".git" || base == ".apps-factory" || base == "DerivedData" || base == "Pods" || base == ".build" || base == "website" {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if name == "PrivacyInfo.xcprivacy" {
			m, e := readPlist(path)
			if e != nil {
				return e
			}
			if len(m) == 0 {
				add("privacy_manifest", "warning", "Empty privacy manifest: "+path)
			}
			for k, v := range m {
				switch k {
				case "NSPrivacyTracking":
					if _, ok := v.(bool); !ok {
						add(k, "error", "Expected boolean in "+path)
					}
				case "NSPrivacyTrackingDomains", "NSPrivacyCollectedDataTypes", "NSPrivacyAccessedAPITypes":
					if items, ok := v.([]any); !ok {
						add(k, "error", "Expected array in "+path)
					} else {
						for _, item := range items {
							if !validPrivacyItem(k, item) {
								add(k, "error", "Malformed declaration in "+path)
								break
							}
						}
					}
				default:
					add(k, "warning", "Unknown privacy manifest key in "+path)
				}
			}
			hasPrivacyManifest = len(m) > 0 || hasPrivacyManifest
		} else if name == "Info.plist" && targetPlist == "" {
			m, e := readPlist(path)
			if e != nil {
				return e
			}
			plistContents = append(plistContents, m)
		} else if strings.HasSuffix(name, ".swift") {
			hasSource = true
			raw, rErr := os.ReadFile(path)
			if rErr != nil {
				return rErr
			}
			{
				s := string(raw)
				if strings.Contains(s, "AVCaptureDevice") || strings.Contains(s, "UIImagePickerController") {
					usesCamera = true
				}
				if strings.Contains(s, "AVAudioRecorder") || strings.Contains(s, "SFSpeechRecognizer") {
					usesMic = true
				}
				if strings.Contains(s, "CLLocationManager") {
					usesLocation = true
				}
				if strings.Contains(s, "ATTrackingManager") {
					usesATT = true
				}
				lower := strings.ToLower(s)
				if strings.Contains(lower, "free trial") || strings.Contains(lower, "introductoryoffer") {
					usesFreeTrial = true
				}
				if strings.Contains(s, "displayPrice") {
					usesDisplayPrice = true
				}
			}
		}
		return nil
	})

	if walkErr != nil {
		add("scan", "error", walkErr.Error())
	}
	if targetPlist != "" {
		m, e := readPlist(targetPlist)
		if e != nil {
			add("built_plist", "error", e.Error())
		} else {
			plistContents = []map[string]any{m}
			add("built_plist", "pass", "Using selected build product")
		}
	}
	if !hasSource && len(plistContents) == 0 {
		add("project", "error", "No Apple app sources or Info.plist found")
	}
	hasKey := func(k string) bool {
		if len(plistContents) != 1 {
			return false
		}
		v := plistContents[0][k]
		if k == "ITSAppUsesNonExemptEncryption" {
			_, ok := v.(bool)
			return ok
		}
		str, _ := v.(string)
		return strings.TrimSpace(str) != ""
	}
	if len(plistContents) > 1 {
		add("target", "warning", "Multiple Info.plist files. Narrow --dir or check the built app.")
	}
	if len(plistContents) == 0 {
		add("info_plist", "warning", "No Info.plist found (may use Xcode generated Info.plist build settings)")
	} else {
		add("info_plist", "pass", fmt.Sprintf("Found %d Info.plist file(s)", len(plistContents)))
		if hasKey("ITSAppUsesNonExemptEncryption") {
			add("export_compliance", "pass", "ITSAppUsesNonExemptEncryption is set (faster TestFlight processing)")
		} else {
			add("export_compliance", "warning", "ITSAppUsesNonExemptEncryption not found in Info.plist; set it to avoid manual TestFlight export compliance prompts")
		}
	}

	if hasPrivacyManifest {
		add("privacy_manifest", "pass", "Found PrivacyInfo.xcprivacy")
	} else {
		add("privacy_manifest", "warning", "No PrivacyInfo.xcprivacy found; verify required-reason API declarations for App Store submission")
	}

	// 2. Privacy usage description checks
	privacyPairs := []struct {
		used bool
		key  string
		name string
	}{
		{usesCamera, "NSCameraUsageDescription", "privacy_camera"},
		{usesMic, "NSMicrophoneUsageDescription", "privacy_microphone"},
		{usesLocation, "NSLocationWhenInUseUsageDescription", "privacy_location"},
		{usesATT, "NSUserTrackingUsageDescription", "privacy_att"},
	}
	for _, pp := range privacyPairs {
		if pp.used {
			if hasKey(pp.key) {
				add(pp.name, "pass", pp.key+" present")
			} else {
				add(pp.name, "warning", "API usage detected in Swift code; ensure "+pp.key+" is set in Info.plist or build settings")
			}
		}
	}

	// 3. StoreKit 3.1.2(c) pricing visibility heuristic
	if usesFreeTrial && !usesDisplayPrice {
		add("storekit_3_1_2c", "warning", "Free trial / introductory offer phrasing found without localized StoreKit 2 displayPrice; verify billed amount is most prominent (Guideline 3.1.2(c))")
	} else if usesFreeTrial && usesDisplayPrice {
		add("storekit_3_1_2c", "pass", "Localized displayPrice detected alongside trial/intro offer code")
	}

	// 4. Optional metadata limits check (matches App Store Connect limits)
	if metadataFile == "" && strict {
		add("metadata_file", "error", "Strict checks require --metadata")
	}
	if metadataFile == "" && defaultPrivacyURL != "" && !validURL(defaultPrivacyURL) {
		add("privacy_url", "warning", "Invalid privacy URL")
	}
	if metadataFile != "" {
		metaPath := metadataFile
		if !filepath.IsAbs(metaPath) {
			metaPath = filepath.Join(dir, metadataFile)
		}
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			add("metadata_file", "error", "Could not read metadata file: "+metaPath)
		} else {
			var m *metadataLimits
			if err := json.Unmarshal(raw, &m); err != nil || m == nil {
				add("metadata_file", "error", "Invalid JSON in metadata file: "+metaPath)
			} else {
				if strict && (strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.Description) == "" || strings.TrimSpace(m.Keywords) == "") {
					add("metadata", "error", "Provide title, description and keywords")
				}
				checkLen := func(field, val string, max int) {
					if len([]rune(val)) > max {
						add("meta_"+field, "error", fmt.Sprintf("%s exceeds %d chars (%d)", field, max, len([]rune(val))))
					} else if val != "" {
						add("meta_"+field, "pass", fmt.Sprintf("%s OK (%d/%d chars)", field, len([]rune(val)), max))
					}
				}
				checkLen("title", m.Title, 30)
				checkLen("subtitle", m.Subtitle, 30)
				if len(m.Keywords) > 100 {
					add("meta_keywords", "error", "Keywords exceed 100 UTF-8 bytes")
				} else {
					checkLen("keywords", m.Keywords, 100)
				}
				checkLen("promotional_text", m.PromotionalText, 170)
				checkLen("description", m.Description, 4000)
				checkLen("release_notes", m.ReleaseNotes, 4000)
				privacyURL := m.PrivacyURL
				if privacyURL == "" {
					privacyURL = defaultPrivacyURL
				}
				if validURL(privacyURL) {
					add("meta_privacy_url", "pass", "HTTPS privacy_url present")
				} else {
					add("meta_privacy_url", "warning", "Missing or non-HTTPS privacy_url")
				}
			}
		}
	}

	rep.Passed = rep.Errors == 0
	return rep
}

// PrintPreflightSummary prints a compact colorized preflight report.
func PrintPreflightSummary(r PreflightReport) {
	green, yellow, red, reset := "\033[32m", "\033[33m", "\033[31m", "\033[0m"
	badge := green + "PASS" + reset
	if !r.Passed {
		badge = red + "FAIL" + reset
	}
	fmt.Printf("%s apps-factory preflight errors=%d warnings=%d\n", badge, r.Errors, r.Warnings)
	for _, c := range r.Checks {
		col := green
		if c.Severity == "warning" {
			col = yellow
		} else if c.Severity == "error" {
			col = red
		}
		fmt.Printf("  %s[%s]%s %s - %s\n", col, strings.ToUpper(c.Severity), reset, c.Name, c.Detail)
	}
}

func validPrivacyItem(key string, item any) bool {
	text := func(v any) bool { s, _ := v.(string); return strings.TrimSpace(s) != "" }
	if key == "NSPrivacyTrackingDomains" {
		return text(item)
	}
	row, ok := item.(map[string]any)
	if !ok {
		return false
	}
	field, list := "NSPrivacyAccessedAPIType", "NSPrivacyAccessedAPITypeReasons"
	if key == "NSPrivacyCollectedDataTypes" {
		field, list = "NSPrivacyCollectedDataType", "NSPrivacyCollectedDataTypePurposes"
		for _, name := range []string{"NSPrivacyCollectedDataTypeLinked", "NSPrivacyCollectedDataTypeTracking"} {
			if _, ok := row[name].(bool); !ok {
				return false
			}
		}
	}
	values, _ := row[list].([]any)
	if !text(row[field]) || len(values) == 0 {
		return false
	}
	for _, v := range values {
		if !text(v) {
			return false
		}
	}
	return true
}
