package main

import (
	"strings"
	"testing"
)

func TestParseXcodebuildLog(t *testing.T) {
	var noisy []string
	for i := 0; i < 120; i++ {
		noisy = append(noisy, "CompileSwift normal arm64 /Users/dev/App/View.swift (in target 'App')")
	}
	noisy = append(noisy,
		"/Users/dev/App/PaywallView.swift:42:17: error: cannot find 'priceLabel' in scope",
		"/Users/dev/App/PaywallView.swift:42:17: error: cannot find 'priceLabel' in scope",
		"/Users/dev/App/HomeView.swift:18:5: warning: result of call to 'load()' is unused",
		"xcodebuild: error: Build failed with exit code 65",
		"Test Case '-[AppTests.CheckoutTests testApplyCoupon]' passed (0.012 seconds).",
		"Test Case '-[AppTests.CheckoutTests testExpiredToken]' failed (0.045 seconds).",
		`Test "focusMovesRightOnAppleTV" passed after 0.003 seconds.`,
		`Test "tvosFocusTrapDetected" failed after 0.010 seconds.`,
	)
	raw := strings.Join(noisy, "\n")

	parsed := ParseXcodebuildLog(raw)
	if len(parsed.Errors) != 2 {
		t.Fatalf("expected 2 deduplicated errors, got %d: %+v", len(parsed.Errors), parsed.Errors)
	}
	if len(parsed.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d: %+v", len(parsed.Warnings), parsed.Warnings)
	}
	if parsed.PassedCount != 2 {
		t.Fatalf("expected 2 passed tests, got %d", parsed.PassedCount)
	}
	if parsed.FailedCount != 2 {
		t.Fatalf("expected 2 failed tests, got %d: %+v", parsed.FailedCount, parsed.FailedTests)
	}
	if parsed.ReductionPct < 90.0 {
		t.Fatalf("expected >90%% log reduction, got %.1f%%", parsed.ReductionPct)
	}
}
