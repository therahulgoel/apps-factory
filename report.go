package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteReports writes report.json and PR-ready factory-report.md (+ optional GitHub Actions summary).
func WriteReports(artifactDir string, r VerifyReport, ciMode bool) error {
	jsonBytes, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(artifactDir, "report.json"), jsonBytes, 0o644); err != nil {
		return err
	}

	md := RenderMarkdownReport(r)
	if err := os.WriteFile(filepath.Join(artifactDir, "factory-report.md"), []byte(md), 0o644); err != nil {
		return err
	}

	if ciMode {
		return appendSummary(md)
	}
	return nil
}
func appendSummary(md string) error {
	if ghSummary := os.Getenv("GITHUB_STEP_SUMMARY"); ghSummary != "" {
		f, openErr := os.OpenFile(ghSummary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if openErr != nil {
			return openErr
		}
		_, err := f.WriteString(md + "\n")
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	return nil
}

// RenderMarkdownReport produces a clean PR-ready Markdown verification summary.
func RenderMarkdownReport(r VerifyReport) string {
	var b strings.Builder
	status := "PASS"
	if !r.Success {
		status = "FAIL"
	}
	b.WriteString(fmt.Sprintf("## apps-factory Verification Report - %s\n\n", status))
	b.WriteString("| Field | Value |\n| :--- | :--- |\n")
	if r.App != "" {
		fmt.Fprintf(&b, "| **App** | `%s` |\n", r.App)
	}
	b.WriteString(fmt.Sprintf("| **Platform** | `%s` |\n", r.Platform))
	b.WriteString(fmt.Sprintf("| **Project** | `%s` (`%s`) |\n", filepath.Base(r.ProjectPath), r.ProjectKind))
	if r.Scheme != "" {
		b.WriteString(fmt.Sprintf("| **Scheme** | `%s` |\n", r.Scheme))
	}
	b.WriteString(fmt.Sprintf("| **Build** | `%v` |\n", r.BuildOK))
	b.WriteString(fmt.Sprintf("| **Isolated** | `%v` |\n", r.Isolated))
	fmt.Fprintf(&b, "| **Tests** | %s (%d passed, %d failed) |\n", r.Tests, r.Parsed.PassedCount, r.Parsed.FailedCount)
	b.WriteString(fmt.Sprintf("| **Duration** | `%.1fs` |\n", r.DurationSec))
	b.WriteString(fmt.Sprintf("| **Log Compression** | `%d -> %d lines (%.1f%% smaller)` |\n", r.Parsed.RawLines, r.Parsed.CompactLines, r.Parsed.ReductionPct))
	if r.SimulatorName != "" {
		b.WriteString(fmt.Sprintf("| **Simulator** | `%s` |\n", r.SimulatorName))
	}
	if len(r.ScreenshotPaths) > 1 {
		b.WriteString(fmt.Sprintf("| **Screenshots** | `%s` |\n", strings.Join(r.ScreenshotPaths, "`, `")))
	} else if r.ScreenshotPath != "" {
		b.WriteString(fmt.Sprintf("| **Screenshot** | `%s` |\n", r.ScreenshotPath))
	}

	if r.Error != "" {
		fmt.Fprintf(&b, "\n**Error** %s\n", r.Error)
	}
	if r.Preflight != nil {
		fmt.Fprintf(&b, "\n**Preflight** %d errors, %d warnings\n", r.Preflight.Errors, r.Preflight.Warnings)
		for _, c := range r.Preflight.Checks {
			if c.Severity != "pass" {
				fmt.Fprintf(&b, "- %s — %s\n", c.Name, c.Detail)
			}
		}
	}
	if len(r.Parsed.Errors) > 0 {
		b.WriteString("\n### Errors\n")
		for _, e := range r.Parsed.Errors {
			if e.File != "" {
				b.WriteString(fmt.Sprintf("- `%s:%s` - %s\n", e.File, e.Line, e.Message))
			} else {
				b.WriteString(fmt.Sprintf("- %s\n", e.Message))
			}
		}
	}

	if len(r.Parsed.FailedTests) > 0 {
		b.WriteString("\n### Failed Tests\n")
		for _, t := range r.Parsed.FailedTests {
			b.WriteString(fmt.Sprintf("- `%s`\n", t))
		}
	}
	return b.String()
}

// PrintHumanSummary prints a compact color-coded terminal summary for developers.
func PrintHumanSummary(r VerifyReport) {
	green, red, cyan, reset := "\033[32m", "\033[31m", "\033[36m", "\033[0m"
	badge := green + "PASS" + reset
	if !r.Success {
		badge = red + "FAIL" + reset
	}
	fmt.Printf("%s apps-factory verify [%s] platform=%s duration=%.1fs\n", badge, r.ProjectKind, r.Platform, r.DurationSec)
	fmt.Printf("%sLog compression:%s %d -> %d lines (%.1f%% reduction)\n", cyan, reset, r.Parsed.RawLines, r.Parsed.CompactLines, r.Parsed.ReductionPct)
	if r.TestsRan {
		fmt.Printf("Tests: %d passed, %d failed\n", r.Parsed.PassedCount, r.Parsed.FailedCount)
	}
	for _, e := range r.Parsed.Errors {
		if e.File != "" {
			fmt.Printf("  %sERROR%s %s:%s - %s\n", red, reset, e.File, e.Line, e.Message)
		} else {
			fmt.Printf("  %sERROR%s %s\n", red, reset, e.Message)
		}
	}
	for _, t := range r.Parsed.FailedTests {
		fmt.Printf("  %sFAIL%s  %s\n", red, reset, t)
	}
	if r.ScreenshotPath != "" {
		fmt.Printf("Screenshot: %s\n", r.ScreenshotPath)
	}
	if r.Error != "" {
		fmt.Println(r.Error)
	}
	if r.Artifacts != "" {
		fmt.Println("Artifacts:", r.Artifacts)
	}
	if r.Preflight != nil {
		PrintPreflightSummary(*r.Preflight)
	}
}
