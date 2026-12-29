package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFactoryHelpersAndPlatforms(t *testing.T) {
	if got := xcodeDestination("macos", nil); got != "platform=macOS" {
		t.Fatalf("expected macOS destination, got %q", got)
	}
	if got := xcodeDestination("ios", nil); got != "generic/platform=iOS Simulator" {
		t.Fatalf("expected iOS simulator destination, got %q", got)
	}
	if got := xcodeDestination("tvos", &Sim{UDID: "ABC-123"}); got != "platform=tvOS Simulator,id=ABC-123" {
		t.Fatalf("expected tvOS simulator destination with UDID, got %q", got)
	}
	if got := xcodeArchiveDestination("tvos"); got != "generic/platform=tvOS" {
		t.Fatalf("expected tvOS archive destination, got %q", got)
	}
	info := ProjectInfo{IOSSims: []Sim{{Name: "Phone", UDID: "A"}, {Name: "Phone", UDID: "B"}}}
	if sims, err := devices(info, VerifyOptions{Platform: "ios", UDID: "B"}); err != nil || len(sims) != 1 || sims[0].UDID != "B" {
		t.Fatal(sims, err)
	}
	if !newer(Sim{Runtime: "iOS-18-10"}, Sim{Runtime: "iOS-18-2"}) {
		t.Fatal("simulator runtime sort")
	}
	// Archive args include workspace flag and destination
	info = ProjectInfo{Kind: "workspace", Path: "/repo/App.xcworkspace"}
	args := BuildArchiveArgs(info, "tvos", "MyAppTV", "/repo/.apps-factory/MyAppTV-tvos.xcarchive")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-workspace /repo/App.xcworkspace") || !strings.Contains(joined, "-destination generic/platform=tvOS") {
		t.Fatalf("unexpected archive args: %s", joined)
	}

	// ResolveAppPath
	if got := ResolveAppPath("/repo", "apps/tv"); got != filepath.Join("/repo", "apps/tv") {
		t.Fatalf("expected resolved relative path, got %q", got)
	}
	if got := ResolveAppPath("/repo", "/abs/tv"); got != "/abs/tv" {
		t.Fatalf("expected unchanged abs path, got %q", got)
	}
}

func TestInitAndLoadFactoryConfig(t *testing.T) {
	tmp := t.TempDir()
	cfgPath, err := InitFactoryFiles(tmp, false)
	if err != nil {
		t.Fatalf("InitFactoryFiles failed: %v", err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected apps-factory.json to exist: %v", err)
	}
	cfg, err := LoadFactoryConfig(tmp)
	if err != nil || cfg == nil {
		t.Fatalf("LoadFactoryConfig failed: %v", err)
	}
	names := cfg.SortedAppNames()
	if len(names) != 2 || names[0] != "ios-app" || names[1] != "tv-app" {
		t.Fatalf("unexpected apps in generated config: %v", names)
	}
	// Second init without --force should fail
	if _, err := InitFactoryFiles(tmp, false); err == nil {
		t.Fatalf("expected error when apps-factory.json already exists")
	}
}

func TestParseRelativeDiagAndHints(t *testing.T) {
	raw := strings.Join([]string{
		"Sources/App/MainView.swift:12:5: error: missing return in global function",
		"✘ Test \"focusMoves\" failed after 0.005 seconds.",
		"** TEST FAILED **",
	}, "\n")
	parsed := ParseXcodebuildLog(raw)
	if len(parsed.Errors) != 1 || parsed.Errors[0].File != "Sources/App/MainView.swift" {
		t.Fatalf("expected relative file diagnostic to parse, got %+v", parsed.Errors)
	}
	if parsed.FailedCount != 1 || !parsed.TestFailedHint {
		t.Fatalf("expected Swift Testing failure and hint, got %+v", parsed)
	}
}

func TestRunShipDryRunAndValidation(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "Package.swift"), []byte("// swift-tools-version:5.9\n"), 0o644)

	plan, err := RunShip(ShipOptions{
		Dir:      tmp,
		Platform: "tvos",
		Scheme:   "MyTVApp",
		NoBump:   true,
	})
	if err == nil || plan.Success {
		t.Fatal("Swift packages cannot be submitted")
	}
	if _, err := RunShip(ShipOptions{Dir: tmp, Platform: "watchos"}); err == nil {
		t.Fatalf("expected error for invalid platform")
	}
}
