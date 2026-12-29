package main

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func builtApp(derived, bundle string) (string, string, error) {
	products, e := filepath.Glob(filepath.Join(derived, "Build", "Products", "*", "*.app"))
	if e != nil {
		return "", "", e
	}
	var app, id string
	for _, p := range products {
		if strings.HasSuffix(p, "-Runner.app") {
			continue
		}
		plistPath := filepath.Join(p, "Info.plist")
		if _, e := os.Stat(plistPath); os.IsNotExist(e) {
			plistPath = filepath.Join(p, "Contents", "Info.plist")
		}
		plist, e := readPlist(plistPath)
		if e != nil {
			return "", "", e
		}
		b, _ := plist["CFBundleIdentifier"].(string)
		if b == "" || bundle != "" && b != bundle {
			continue
		}
		if app != "" {
			return "", "", fmt.Errorf("ambiguous .app products; set bundle_id or --skip-sim")
		}
		app, id = p, b
	}
	if app == "" {
		return "", "", fmt.Errorf("no matching simulator app for %s; use --skip-sim for libraries", bundle)
	}
	return app, id, nil
}
func capture(derived, art string, s Sim, bundle string) (string, error) {
	app, id, e := builtApp(derived, bundle)
	if e != nil {
		return "", e
	}
	sim := func(args ...string) error {
		_, e := output("", "xcrun", append([]string{"simctl"}, args...)...)
		return e
	}
	if s.State != "Booted" {
		// bootstatus -b also works if xcodebuild booted the device during tests.
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = exec.CommandContext(ctx, "xcrun", "simctl", "shutdown", s.UDID).Run()
		}()
	}
	for _, args := range [][]string{{"bootstatus", s.UDID, "-b"}, {"install", s.UDID, app}, {"launch", "--terminate-running-process", s.UDID, id}} {
		if e := sim(args...); e != nil {
			return "", e
		}
	}
	select {
	case <-time.After(2 * time.Second):
	case <-runContext.Done():
		return "", runContext.Err()
	}
	path := filepath.Join(art, filepath.Base(s.UDID)+".png")
	if e := sim("io", s.UDID, "screenshot", path); e != nil {
		return "", e
	}
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	if _, e = png.Decode(f); e != nil {
		return "", fmt.Errorf("invalid screenshot: %w", e)
	}
	return path, nil
}
