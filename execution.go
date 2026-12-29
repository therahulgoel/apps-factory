package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var runContext = context.Background()
var commandTimeout = 30 * time.Minute

func command(name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(runContext, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 3 * time.Second
	return cmd
}

func output(dir, name string, args ...string) ([]byte, error) {
	cmd := command(name, args...)
	cmd.Dir = dir
	b, e := cmd.Output()
	if e != nil {
		if runContext.Err() != nil {
			return nil, runContext.Err()
		}
		var ex *exec.ExitError
		if errors.As(e, &ex) {
			return nil, fmt.Errorf("%s: %w: %.800s", name, e, ex.Stderr)
		}
	}
	return b, e
}

func runLogged(dir, logPath, name string, args ...string) error {
	return runLoggedEnv(dir, logPath, nil, name, args...)
}
func runLoggedEnv(dir, logPath string, env []string, name string, args ...string) error {
	f, e := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	cmd := command(name, args...)
	cmd.Dir = dir
	if len(env) > 0 {
		for _, val := range cmd.Environ() {
			if strings.HasPrefix(val, "DELIVER_") || strings.HasPrefix(val, "PILOT_") || strings.HasPrefix(val, "APPS_FACTORY_STORE_PARAMS=") {
				continue
			}
			cmd.Env = append(cmd.Env, val)
		}
		cmd.Env = append(cmd.Env, env...)
	}
	cmd.Stdout = f
	cmd.Stderr = f
	e = cmd.Run()
	closeErr := f.Close()
	if runContext.Err() != nil {
		return runContext.Err()
	}
	if e != nil {
		return fmt.Errorf("%s: %w (see %s)", name, e, logPath)
	}
	return closeErr
}

func runDir(root string) (string, error) {
	base := filepath.Join(root, ".apps-factory")
	if err := os.Mkdir(base, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	st, err := os.Lstat(base)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("unsafe artifact directory %s", base)
	}
	dir, err := os.MkdirTemp(base, "run-")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(dir, "active"), nil, 0600); err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(dir, ".owned"), []byte("apps-factory-v1"), 0600); err != nil {
		return "", err
	}
	return dir, nil
}

func checkout(root, art string) (string, func() error, error) {
	b, e := output(root, "git", "rev-parse", "--show-prefix")
	if e != nil {
		return "", nil, fmt.Errorf("isolation requires Git: %w", e)
	}
	wt := filepath.Join(art, "worktree")
	if _, e = output(root, "git", "worktree", "add", "--detach", wt, "HEAD"); e != nil {
		return "", nil, e
	}
	return filepath.Join(wt, strings.TrimSuffix(string(b), "\n")), func() error { return removeCheckout(root, wt) }, nil
}
func removeCheckout(root, wt string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "git", "-C", root, "worktree", "remove", "--force", wt).Run()
}

func readPlist(path string) (map[string]any, error) {
	b, e := output("", "/usr/bin/plutil", "-convert", "json", "-o", "-", "--", path)
	if e != nil {
		return nil, e
	}
	var v map[string]any
	e = json.Unmarshal(b, &v)
	if e == nil && v == nil {
		e = errors.New("expected a plist dictionary")
	}
	return v, e
}

func validateDoctor(dir, platform string, release bool, export string) map[string]string {
	checks := map[string]string{}
	for _, name := range []string{"swift", "git", "xcodebuild", "xcrun", "plutil"} {
		if _, e := exec.LookPath(name); e != nil {
			checks[name] = e.Error()
		}
	}
	if _, e := output("", "xcodebuild", "-version"); e != nil {
		checks["Xcode"] = e.Error()
	}
	info, e := DetectProject(dir)
	if e != nil {
		checks["project"] = e.Error()
	} else if info.Kind == "none" {
		checks["project"] = "No Apple project or Swift package here. Use --dir to select an app."
	} else if info.Kind != "spm" {
		if len(info.Schemes) == 0 {
			checks["schemes"] = "Share a scheme in Xcode"
		}
		if platform == "ios" && len(info.IOSSims) == 0 || platform == "tvos" && len(info.TVOSSims) == 0 {
			checks["runtime"] = "Install an available " + platform + " simulator in Xcode"
			if info.SimError != "" {
				checks["runtime"] = info.SimError
			}
		}
	}
	if release {
		if export == "" {
			export = "ExportOptions.plist"
		}
		if _, e := readPlist(ResolveAppPath(dir, export)); e != nil {
			checks["export"] = "Check ExportOptions.plist"
		}
		keyPath := os.Getenv("ASC_API_KEY_PATH")
		if st, e := os.Stat(keyPath); e != nil || !filepath.IsAbs(keyPath) || !st.Mode().IsRegular() || st.Size() == 0 {
			checks["key"] = "Set ASC_API_KEY_PATH to an absolute private key path"
		}
		if os.Getenv("ASC_API_KEY_ID") == "" || os.Getenv("ASC_API_ISSUER_ID") == "" {
			checks["upload"] = "Set ASC_API_KEY_ID and ASC_API_ISSUER_ID"
		}
		if b, e := output("", "security", "find-identity", "-v", "-p", "codesigning"); e != nil || !strings.Contains(string(b), "1)") {
			checks["signing"] = "No local signing identity detected"
		}
	}
	return checks
}
