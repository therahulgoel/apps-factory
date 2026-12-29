package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Run only an explicitly selected, trusted project's configured UI test flow.
func snapshot(a AppConfig, locale string, frame bool) (map[string]any, error) {
	if a.Platform == "macos" {
		return nil, errors.New("snapshot requires an iOS or tvOS UI test project")
	}
	if _, e := os.Stat(filepath.Join(a.Dir, "fastlane", "Snapfile")); e != nil {
		return nil, errors.New("configure fastlane/Snapfile and a shared XCUITest scheme first")
	}
	art, e := runDir(a.Dir)
	if e != nil {
		return nil, e
	}
	defer os.Remove(filepath.Join(art, "active"))
	dir := filepath.Join(art, "screenshots")
	if e = os.Mkdir(dir, 0700); e != nil {
		return nil, e
	}
	log := filepath.Join(art, "snapshot.log")
	args := []string{"snapshot", "--output_directory", dir, "--skip_open_summary", "true", "--erase_simulator", "false", "--clear_previous_screenshots", "false"}
	if locale != "" {
		args = append(args, "--languages", locale)
	}
	if e = runLogged(a.Dir, log, "fastlane", args...); e != nil {
		return nil, e
	}
	if frame {
		// A reviewed Framefile and localized title files are optional.
		config := filepath.Join(a.Dir, "fastlane", "framing")
		if st, e := os.Stat(config); e == nil && st.IsDir() {
			e = filepath.WalkDir(config, func(path string, d os.DirEntry, e error) error {
				if e != nil {
					return e
				}
				rel, e := filepath.Rel(config, path)
				if e != nil {
					return e
				}
				dest := filepath.Join(dir, rel)
				if d.IsDir() {
					return os.MkdirAll(dest, 0700)
				}
				if !d.Type().IsRegular() {
					return fmt.Errorf("expected regular framing asset %s", rel)
				}
				b, e := os.ReadFile(path)
				if e != nil {
					return e
				}
				return writeNew(dest, b)
			})
			if e != nil {
				return nil, e
			}
		}
		if e = runLogged(dir, log, "fastlane", "frameit"); e != nil {
			return nil, e
		}
	}
	var paths []string
	framed := 0
	e = filepath.WalkDir(dir, func(path string, entry os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if entry.Type().IsRegular() && strings.HasSuffix(strings.ToLower(path), ".png") {
			paths = append(paths, path)
			if strings.Contains(strings.ToLower(entry.Name()), "_framed") {
				framed++
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	if len(paths) == 0 || frame && framed == 0 {
		return nil, fmt.Errorf("requested screenshots missing, inspect %s", log)
	}
	return map[string]any{"success": true, "artifacts": art, "screenshot_paths": paths, "frames": framed}, nil
}
