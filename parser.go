package main

import (
	"bufio"
	"io"
	"regexp"
	"strings"
)

// Issue represents a single compiler/build diagnostic parsed from xcodebuild output.
type Issue struct {
	Severity string `json:"severity"` // "error" or "warning"
	File     string `json:"file,omitempty"`
	Line     string `json:"line,omitempty"`
	Message  string `json:"message"`
}

// ParsedLog holds the token-lean summary of a raw xcodebuild log.
type ParsedLog struct {
	Errors          []Issue  `json:"errors"`
	Warnings        []Issue  `json:"warnings"`
	FailedTests     []string `json:"failed_tests"`
	PassedCount     int      `json:"passed_tests"`
	FailedCount     int      `json:"failed_test_count"`
	RawLines        int      `json:"raw_lines"`
	CompactLines    int      `json:"compact_lines"`
	ReductionPct    float64  `json:"reduction_pct"`
	BuildFailedHint bool     `json:"build_failed_hint,omitempty"`
	TestFailedHint  bool     `json:"test_failed_hint,omitempty"`
}

var (
	reFileDiag    = regexp.MustCompile(`^([^:\n]+?\.(?:swift|m|mm|h|c|cc|cpp|metal|storyboard|xib|plist)):(\d+):(?:\d+:)?\s*(error|warning):\s*(.+)$`)
	reGenericErr  = regexp.MustCompile(`^(?:xcodebuild:\s*)?(?:fatal\s+)?error:\s*(.+)$`)
	reTestFailed  = regexp.MustCompile(`Test [Cc]ase '([^']+)' failed`)
	reTestPassed  = regexp.MustCompile(`Test [Cc]ase '([^']+)' passed`)
	reSwiftPassed = regexp.MustCompile(`(?:✔\s+)?Test\s+"?([^"]+?)"?\s+passed`)
	reSwiftFailed = regexp.MustCompile(`(?:✘\s+)?Test\s+"?([^"]+?)"?\s+failed`)
)

// ParseXcodebuildLog compresses raw xcodebuild output into structured diagnostics.
func ParseXcodebuildLog(raw string) ParsedLog {
	parsed, _ := parseLog(strings.NewReader(raw))
	return parsed
}
func parseLog(r io.Reader) (ParsedLog, error) {
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 64*1024), 16<<20)
	res := ParsedLog{}

	seenErr := make(map[string]bool)
	seenWarn := make(map[string]bool)
	seenFail := make(map[string]bool)

	for lines.Scan() {
		res.RawLines++
		rawLine := lines.Text()
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		if strings.Contains(line, "** BUILD FAILED **") {
			res.BuildFailedHint = true
			continue
		}
		if strings.Contains(line, "** TEST FAILED **") {
			res.TestFailedHint = true
			continue
		}

		if m := reFileDiag.FindStringSubmatch(line); m != nil {
			iss := Issue{
				File:     m[1],
				Line:     m[2],
				Severity: m[3],
				Message:  strings.TrimSpace(m[4]),
			}
			key := iss.File + ":" + iss.Line + ":" + iss.Message
			if iss.Severity == "error" {
				if !seenErr[key] {
					seenErr[key] = true
					res.Errors = append(res.Errors, iss)
				}
			} else {
				if !seenWarn[key] {
					seenWarn[key] = true
					res.Warnings = append(res.Warnings, iss)
				}
			}
			continue
		}

		if m := reGenericErr.FindStringSubmatch(line); m != nil {
			msg := strings.TrimSpace(m[1])
			if !seenErr[msg] {
				seenErr[msg] = true
				res.Errors = append(res.Errors, Issue{Severity: "error", Message: msg})
			}
			continue
		}

		if m := reTestFailed.FindStringSubmatch(line); m != nil {
			name := m[1]
			if !seenFail[name] {
				seenFail[name] = true
				res.FailedTests = append(res.FailedTests, name)
			}
			continue
		}

		if m := reSwiftFailed.FindStringSubmatch(line); m != nil {
			name := m[1]
			if !seenFail[name] {
				seenFail[name] = true
				res.FailedTests = append(res.FailedTests, name)
			}
			continue
		}

		if reTestPassed.MatchString(line) || reSwiftPassed.MatchString(line) {
			res.PassedCount++
		}
	}

	res.FailedCount = len(res.FailedTests)
	res.CompactLines = len(res.Errors) + len(res.Warnings) + len(res.FailedTests) + 1
	if res.RawLines > 0 && res.CompactLines < res.RawLines {
		res.ReductionPct = float64(res.RawLines-res.CompactLines) * 100.0 / float64(res.RawLines)
	}
	return res, lines.Err()
}
