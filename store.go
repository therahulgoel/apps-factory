package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var buildPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`)
var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

type storeOptions struct {
	Command, Version, Build, Group, Locale, Images string
	Execute, Wait                                  bool
}

func storeAction(a AppConfig, o storeOptions) (map[string]any, error) {
	r := map[string]any{"app": a.BundleID, "platform": a.Platform, "command": o.Command, "success": true}
	if a.BundleID == "" || !isValidPlatform(a.Platform) {
		return nil, errors.New("set bundle_id and platform in apps-factory.json")
	}
	if o.Version != "" && !buildPattern.MatchString(o.Version) || o.Build != "" && !buildPattern.MatchString(o.Build) {
		return nil, errors.New("use numeric versions and build numbers")
	}
	if (o.Command == "release" || o.Command == "submit" || o.Command == "distribute" || o.Wait || o.Build != "") && (o.Version == "" || o.Build == "") {
		return nil, errors.New("select the exact --version and --build")
	}
	if o.Command == "distribute" && strings.TrimSpace(o.Group) == "" {
		return nil, errors.New("supply an existing --group")
	}
	if o.Version != "" {
		r["version"] = o.Version
	}
	if o.Build != "" {
		r["build"] = o.Build
	}
	if o.Group != "" {
		r["group"] = o.Group
	}
	if o.Command == "sync" {
		if o.Version == "" || !localePattern.MatchString(o.Locale) {
			return nil, errors.New("sync requires --version and a valid --locale")
		}
		if a.Metadata == "" && o.Images == "" {
			return nil, errors.New("set metadata_file or pass --screenshots DIRECTORY")
		}
		if a.Metadata != "" {
			pf := preflight(a.Dir, a.Metadata, a.PrivacyURL, false)
			if !pf.Passed {
				return nil, fmt.Errorf("fix preflight errors before sync: %v", pf.Checks)
			}
			r["metadata"] = a.Metadata
		}
		if o.Images != "" {
			dir := ResolveAppPath(a.Dir, o.Images)
			count, e := validateImages(dir, a.Platform)
			if e != nil {
				return nil, e
			}
			r["image_count"] = count
			r["screenshots"] = dir
		}
		r["locale"] = o.Locale
	}
	if o.Command != "auth" && o.Command != "status" {
		r["dry_run"] = !o.Execute
		if !o.Execute {
			return r, nil
		}
	}
	c, e := credentials("", "")
	if e != nil {
		return nil, e
	}
	if e = c.selectApp(a); e != nil {
		return nil, e
	}
	r["app_id"] = c.appID
	if o.Command == "auth" {
		return r, nil
	}
	if o.Command != "sync" {
		b, e := c.status(o.Version, o.Build, o.Wait)
		if e != nil {
			return nil, e
		}
		r["result"] = b
		if o.Command == "status" {
			return r, nil
		}
		if b.State != "VALID" || b.Expired {
			return nil, errors.New("build is not ready for distribution")
		}
		if o.Command == "release" {
			return r, c.release(b)
		}
		if o.Command == "distribute" {
			return r, c.distribute(b, o.Group)
		}
	}
	return r, deliver(a, o)
}

// Limit the upload directory to localized PNGs. Never hand raw artifact folders to deliver.
func validateImages(dir, platform string) (int, error) {
	n := 0
	e := filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			if rel == "." || localePattern.MatchString(rel) {
				return nil
			}
			return fmt.Errorf("expected locale folder, got %s", rel)
		}
		if !d.Type().IsRegular() || !localePattern.MatchString(filepath.Dir(rel)) || !strings.HasSuffix(rel, ".png") {
			return fmt.Errorf("expected locale/screen.png, got %s", rel)
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		defer f.Close()
		cfg, e := png.DecodeConfig(f)
		if e != nil {
			return e
		}
		if !knownSize(cfg.Width, cfg.Height, platform) {
			return fmt.Errorf("unrecognized %s screenshot size %dx%d in %s", platform, cfg.Width, cfg.Height, rel)
		}
		n++
		return nil
	})
	if e == nil && n == 0 {
		e = errors.New("no localized PNGs found")
	}
	return n, e
}

// An isolated Fastfile prevents accidental execution of project lanes or Deliverfiles.
// The private key is read from its original path by Fastlane, never copied into the run.
const storeLane = `require "json"
lane :publish_selected do
  params = JSON.parse(File.read(ENV.fetch("APPS_FACTORY_STORE_PARAMS")), symbolize_names: true)
  api = app_store_connect_api_key(key_id: ENV.fetch("ASC_API_KEY_ID"),
    issuer_id: ENV.fetch("ASC_API_ISSUER_ID"), key_filepath: ENV.fetch("ASC_API_KEY_PATH"),
    in_house: false)
  upload_to_app_store(**params.merge(api_key: api))
end
`

func deliver(a AppConfig, o storeOptions) error {
	temp, e := os.MkdirTemp("", "af-store-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(temp)
	lane := filepath.Join(temp, "fastlane")
	if e = os.Mkdir(lane, 0700); e != nil {
		return e
	}
	submit := o.Command == "submit"
	plat := a.Platform
	if plat == "macos" {
		plat = "osx"
	}
	params := map[string]any{"app_identifier": a.BundleID, "platform": plat, "app_version": o.Version, "skip_binary_upload": true, "skip_metadata": submit || a.Metadata == "", "skip_screenshots": submit || o.Images == "", "overwrite_screenshots": false, "submit_for_review": submit, "automatic_release": false, "force": true, "precheck_include_in_app_purchases": false}
	if submit {
		params["build_number"] = o.Build
	} else {
		if o.Images != "" {
			params["screenshots_path"] = ResolveAppPath(a.Dir, o.Images)
		}
		if a.Metadata != "" {
			data, e := os.ReadFile(ResolveAppPath(a.Dir, a.Metadata))
			if e != nil {
				return e
			}
			var m metadataLimits
			if e = json.Unmarshal(data, &m); e != nil {
				return e
			}
			dir := filepath.Join(temp, "metadata", o.Locale)
			if e = os.MkdirAll(dir, 0700); e != nil {
				return e
			}
			if m.PrivacyURL == "" {
				m.PrivacyURL = a.PrivacyURL
			}
			for k, v := range map[string]string{"name": m.Title, "subtitle": m.Subtitle, "keywords": m.Keywords, "description": m.Description, "promotional_text": m.PromotionalText, "release_notes": m.ReleaseNotes, "privacy_url": m.PrivacyURL} {
				if v != "" {
					if e = os.WriteFile(filepath.Join(dir, k+".txt"), []byte(v), 0600); e != nil {
						return e
					}
				}
			}
			params["metadata_path"] = filepath.Dir(dir)
		}
	}
	raw, e := json.Marshal(params)
	if e != nil {
		return e
	}
	if e = writeNew(filepath.Join(lane, "params.json"), raw); e != nil {
		return e
	}
	if e = writeNew(filepath.Join(lane, "Fastfile"), []byte(storeLane)); e != nil {
		return e
	}
	art, e := runDir(a.Dir)
	if e != nil {
		return e
	}
	defer os.Remove(filepath.Join(art, "active"))
	return runLoggedEnv(temp, filepath.Join(art, "store.log"), []string{"APPS_FACTORY_STORE_PARAMS=" + filepath.Join(lane, "params.json"), "FASTLANE_SKIP_UPDATE_CHECK=1", "FASTLANE_OPT_OUT_USAGE=1"}, "fastlane", "publish_selected")
}
