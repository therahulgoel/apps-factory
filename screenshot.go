package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

type shotOptions struct {
	Plan, Locale, Appearance string
	Delay                    time.Duration
	Store                    bool
}
type screen struct {
	Name string   `json:"name"`
	URL  string   `json:"url,omitempty"`
	Args []string `json:"args,omitempty"`
}

var screenName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (o shotOptions) validate() error {
	for _, locale := range strings.Split(o.Locale, ",") {
		if !localePattern.MatchString(locale) {
			return fmt.Errorf("invalid locale %q", locale)
		}
	}
	for _, mode := range strings.Split(o.Appearance, ",") {
		if mode != "current" && mode != "light" && mode != "dark" {
			return fmt.Errorf("invalid appearance %q", mode)
		}
	}
	if o.Delay < 0 {
		return errors.New("delay must be nonnegative")
	}
	return nil
}
func screens(work, path string) ([]screen, error) {
	if path == "" {
		return []screen{{Name: "launch"}}, nil
	}
	raw, e := os.ReadFile(ResolveAppPath(work, path))
	if e != nil {
		return nil, e
	}
	var plan struct {
		Screens []screen `json:"screens"`
	}
	if e = json.Unmarshal(raw, &plan); e != nil {
		return nil, e
	}
	if len(plan.Screens) == 0 {
		return nil, errors.New("plan needs at least one screen")
	}
	seen := map[string]bool{}
	for _, v := range plan.Screens {
		if seen[v.Name] || !screenName.MatchString(v.Name) {
			return nil, fmt.Errorf("invalid or duplicate screen %q", v.Name)
		}
		seen[v.Name] = true
		if v.URL != "" {
			u, e := url.Parse(v.URL)
			if e != nil || u.Scheme == "" || u.Scheme == "file" || u.Scheme == "javascript" {
				return nil, errors.New("invalid app deep link")
			}
		}
	}
	return plan.Screens, nil
}
func knownSize(w, h int, platform string) bool {
	if platform == "tvos" {
		return w == 1920 && h == 1080 || w == 3840 && h == 2160
	}
	if platform == "macos" {
		return w == 1280 && h == 800 || w == 1440 && h == 900 || w == 2560 && h == 1600 || w == 2880 && h == 1800
	}
	if w > h {
		w, h = h, w
	}
	return strings.Contains(" 1398x2034 2007x2853 1260x2736 1290x2796 1320x2868 1284x2778 1242x2688 1179x2556 1206x2622 1170x2532 1125x2436 1080x2340 1242x2208 750x1334 640x1096 640x1136 600x1136 640x920 640x960 600x960 2064x2752 2048x2732 1488x2266 1512x2316 1668x2420 1668x2388 1640x2360 1668x2224 1536x2008 1536x2048 1496x2048 768x1004 768x1024 748x1024 ", fmt.Sprintf(" %dx%d ", w, h))
}
func capture(derived, art string, s Sim, bundle, work string, o shotOptions) (paths []string, err error) {
	app, id, e := builtApp(derived, bundle)
	if e != nil {
		return nil, e
	}
	plan, e := screens(work, o.Plan)
	if e != nil {
		return nil, e
	}
	sim := func(args ...string) error {
		_, e := output("", "xcrun", append([]string{"simctl"}, args...)...)
		return e
	}
	restore := func(args ...string) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if e := exec.CommandContext(ctx, "xcrun", append([]string{"simctl"}, args...)...).Run(); e != nil {
			err = errors.Join(err, fmt.Errorf("simulator cleanup %s failed: %w", args[0], e))
		}
	}
	if e = sim("bootstatus", s.UDID, "-b"); e != nil {
		return nil, e
	}
	if s.State != "Booted" {
		defer restore("shutdown", s.UDID)
	}
	if e = sim("install", s.UDID, app); e != nil {
		return nil, e
	}
	if o.Locale == "" {
		o.Appearance = "current"
		o.Delay = 2 * time.Second
	}
	if o.Appearance != "current" {
		b, e := output("", "xcrun", "simctl", "ui", s.UDID, "appearance")
		if e != nil {
			return nil, e
		}
		original := strings.ToLower(strings.TrimSpace(string(b)))
		if original != "light" && original != "dark" {
			return nil, errors.New("cannot determine original appearance")
		}
		defer restore("ui", s.UDID, "appearance", original)
	}
	for _, mode := range strings.Split(o.Appearance, ",") {
		if mode != "current" {
			if e = sim("ui", s.UDID, "appearance", mode); e != nil {
				return nil, e
			}
		}
		for _, locale := range strings.Split(o.Locale, ",") {
			for i, v := range plan {
				args := []string{"launch", "--terminate-running-process", s.UDID, id}
				if locale != "" {
					args = append(args, "-AppleLanguages", "("+locale+")", "-AppleLocale", strings.ReplaceAll(locale, "-", "_"))
				}
				if e = sim(append(args, v.Args...)...); e != nil {
					return nil, e
				}
				if v.URL != "" {
					if e = sim("openurl", s.UDID, v.URL); e != nil {
						return nil, e
					}
				}
				select {
				case <-time.After(o.Delay):
				case <-runContext.Done():
					return nil, runContext.Err()
				}
				path := filepath.Join(art, filepath.Base(s.UDID)+".png")
				if locale != "" {
					dir := filepath.Join(art, "screenshots", locale)
					if e = os.MkdirAll(dir, 0700); e != nil {
						return nil, e
					}
					path = filepath.Join(dir, fmt.Sprintf("%02d-%s-%s-%s.png", i+1, v.Name, mode, filepath.Base(s.UDID)))
				}
				if e = sim("io", s.UDID, "screenshot", path); e != nil {
					return nil, e
				}
				f, e := os.Open(path)
				if e != nil {
					return nil, e
				}
				img, e := png.Decode(f)
				f.Close()
				if e != nil {
					return nil, fmt.Errorf("invalid screenshot: %w", e)
				}
				if o.Store {
					platform := "ios"
					if strings.Contains(strings.ToLower(s.Runtime), "tvos") {
						platform = "tvos"
					}
					size := img.Bounds().Size()
					if !knownSize(size.X, size.Y, platform) {
						return nil, fmt.Errorf("unrecognized %s screenshot dimensions %dx%d", platform, size.X, size.Y)
					}
				}
				paths = append(paths, path)
			}
		}
	}
	return paths, nil
}
