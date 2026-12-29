package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunPreflight(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "Info.plist"), []byte("<plist><dict><key>CFBundleIdentifier</key><string>com.example.app</string></dict></plist>"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "Paywall.swift"), []byte("let label = \"Start 3-day free trial\""), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "Camera.swift"), []byte("let cam = AVCaptureDevice.self"), 0o644)

	meta := `{"title":"This title is way longer than thirty characters limit","subtitle":"Short sub","keywords":"a,b,c","privacy_url":"https://example.com/privacy"}`
	metaPath := filepath.Join(tmp, "metadata.json")
	_ = os.WriteFile(metaPath, []byte(meta), 0o644)

	rep := RunPreflight(tmp, metaPath)
	if rep.Passed {
		t.Fatalf("expected preflight to fail due to >30 char title")
	}
	if rep.Errors != 1 {
		t.Fatalf("expected 1 error, got %d (%+v)", rep.Errors, rep.Checks)
	}
	if rep.Warnings < 2 {
		t.Fatalf("expected warnings for camera privacy key & 3.1.2(c), got %d (%+v)", rep.Warnings, rep.Checks)
	}
}

func TestRunPreflightPassingWithManifestAndPrivacyURLFallback(t *testing.T) {
	tmp := t.TempDir()
	plist := `<plist><dict><key>ITSAppUsesNonExemptEncryption</key><false/><key>NSCameraUsageDescription</key><string>Scan</string></dict></plist>`
	_ = os.WriteFile(filepath.Join(tmp, "Info.plist"), []byte(plist), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "PrivacyInfo.xcprivacy"), []byte("<plist><dict><key>NSPrivacyTracking</key><false/></dict></plist>"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "Paywall.swift"), []byte("let p = product.displayPrice; let t = \"free trial\""), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "Camera.swift"), []byte("let c = AVCaptureDevice.self"), 0o644)

	meta := `{"title":"PocketTV","subtitle":"Watch together","keywords":"tv,video","release_notes":"v1.0.0 launch"}`
	metaPath := filepath.Join(tmp, "metadata.json")
	_ = os.WriteFile(metaPath, []byte(meta), 0o644)

	rep := RunPreflightWithDefaults(tmp, metaPath, "https://example.com/privacy")
	if !rep.Passed || rep.Errors != 0 || rep.Warnings != 0 {
		t.Fatalf("expected clean pass with 0 errors and 0 warnings, got %+v", rep)
	}
}
