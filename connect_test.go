package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mockApple(t *testing.T) *[]string {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	data, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "test.p8")
	if e = os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: data}), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("ASC_API_KEY_ID", "test")
	t.Setenv("ASC_API_ISSUER_ID", "test")
	t.Setenv("ASC_API_KEY_PATH", path)
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	var calls []string
	http.DefaultTransport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.appstoreconnect.apple.com" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Fatalf("bad Apple request")
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		code := 200
		body := ""
		switch r.URL.Path {
		case "/v1/apps":
			body = `{"data":[{"id":"123","attributes":{"bundleId":"dev.one"}}]}`
		case "/v1/builds":
			state := os.Getenv("MOCK_STATE")
			if state == "" {
				state = "VALID"
			}
			body = fmt.Sprintf(`{"data":[{"id":"B","attributes":{"version":"10","processingState":"%s"},"relationships":{"preReleaseVersion":{"data":{"id":"V"}}}}],"included":[{"type":"preReleaseVersions","id":"V","attributes":{"platform":"IOS","version":"1.0"}}]}`, state)
		case "/v1/betaGroups":
			body = `{"data":[{"id":"G","attributes":{"name":"QA"}}]}`
		case "/v1/apps/123/appStoreVersions":
			body = `{"data":[{"id":"S","attributes":{"platform":"IOS","versionString":"1.0","appStoreState":"PENDING_DEVELOPER_RELEASE"},"relationships":{"build":{"data":{"id":"B"}}}}]}`
		case "/v1/appStoreVersionReleaseRequests", "/v1/betaGroups/G/relationships/builds":
			raw, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || !json.Valid(raw) {
				t.Fatal("invalid write")
			}
			code = 204
		default:
			code = 403
			body = `{"errors":[{"code":"FORBIDDEN"}]}`
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	return &calls
}
func TestAppleFlows(t *testing.T) {
	root := fixture(t)
	calls := mockApple(t)
	args := []string{"--dir", root, "--app", "one", "--json"}
	selected := append(append([]string{}, args...), "--version", "1.0", "--build", "10")
	for _, cmd := range []string{"submit", "release", "distribute"} {
		opts := append([]string{cmd}, selected...)
		if cmd == "distribute" {
			opts = append(opts, "--group", "QA")
		}
		invoke(t, 0, opts...)
	}
	invoke(t, 0, append([]string{"sync", "--version", "1.0"}, args...)...)
	if len(*calls) != 0 {
		t.Fatal("preview contacted Apple")
	}
	invoke(t, 0, append([]string{"auth", "login"}, args...)...)
	invoke(t, 0, append([]string{"status", "--wait"}, selected...)...)
	invoke(t, 0, append([]string{"release", "--execute"}, selected...)...)
	invoke(t, 0, append([]string{"distribute", "--execute", "--group", "QA"}, selected...)...)
	invoke(t, 1, append([]string{"distribute", "--execute", "--group", "Other"}, selected...)...)
	invoke(t, 1, append([]string{"release", "--execute"}, args...)...)
	if !strings.Contains(strings.Join(*calls, " "), "POST /v1/betaGroups/G/relationships/builds") || !strings.Contains(strings.Join(*calls, " "), "POST /v1/appStoreVersionReleaseRequests") {
		t.Fatal(*calls)
	}
	file(t, filepath.Join(filepath.Dir(os.Getenv("TRACE")), "fastlane"), `#!/bin/sh
test "$1" = publish_selected && test -s fastlane/Fastfile && cat fastlane/params.json >> "$TRACE"`)
	invoke(t, 0, append([]string{"submit", "--execute"}, selected...)...)
	invoke(t, 0, append([]string{"sync", "--execute", "--version", "1.0"}, args...)...)
	if !strings.Contains(read(t, os.Getenv("TRACE")), `"submit_for_review":true`) {
		t.Fatal("missing review request")
	}
	t.Setenv("MOCK_STATE", "INVALID")
	invoke(t, 1, append([]string{"status"}, selected...)...)
	t.Setenv("MOCK_STATE", "PROCESSING")
	invoke(t, 1, append([]string{"distribute", "--execute", "--group", "QA"}, selected...)...)
	invoke(t, 1, append([]string{"status", "--wait", "--timeout", "50ms"}, selected...)...)
	c, e := credentials("", "")
	if e != nil {
		t.Fatal(e)
	}
	for platform, expected := range map[string]string{"ios": "IOS", "tvos": "TV_OS", "macos": "MAC_OS"} {
		if err := c.selectApp(AppConfig{Platform: platform, BundleID: "dev.one"}); err != nil || c.platform != expected {
			t.Fatalf("%s resolved to %s, %v", platform, c.platform, err)
		}
	}
	if _, e = c.request("GET", "https://example.org/v1/builds", nil); e == nil {
		t.Fatal("untrusted host")
	}
	if _, e = c.request("GET", appleAPI+"/v1/unknown", nil); e == nil {
		t.Fatal("403 accepted")
	}
}
func TestDiscoveryAndCapture(t *testing.T) {
	root := fixture(t)
	invoke(t, 0, "init", "--discover", "--force", "--dir", root, "--json")
	cfg, e := LoadFactoryConfig(root)
	if e != nil || len(cfg.Apps) != 2 || cfg.Apps["One-tvos"].BundleID != "dev.one" {
		t.Fatal(cfg, e)
	}
	invoke(t, 0, "agents", "--dir", root, "--json")
	invoke(t, 1, "agents", "--dir", root, "--json")
	invoke(t, 0, "doctor", "--dir", root, "--all", "--json")
	tmp := t.TempDir()
	f, e := os.Create(filepath.Join(tmp, "img.png"))
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 750, 1334))); e != nil {
		t.Fatal(e)
	}
	f.Close()
	t.Setenv("PNG", f.Name())
	file(t, root+"/apps/One/plan.json", `{"screens":[{"name":"home"},{"name":"stats","url":"orbit://stats","args":["-demo"]}]}`)
	out := invoke(t, 0, "screenshots", "--app", "One-ios", "--dir", root, "--locale", "en-US,de-DE", "--appearance", "light,dark", "--plan", "plan.json", "--delay", "0s", "--store", "--json")
	var r VerifyReport
	if e = json.Unmarshal([]byte(out), &r); e != nil || len(r.ScreenshotPaths) != 8 {
		t.Fatal(out)
	}
	if n, e := validateImages(filepath.Join(r.Artifacts, "screenshots"), "ios"); e != nil || n != 8 {
		t.Fatal(n, e)
	}
	if !strings.Contains(read(t, os.Getenv("TRACE")), "openurl A orbit://stats") {
		t.Fatal("deep link")
	}
	if _, e = validateImages(filepath.Join(r.Artifacts, "screenshots"), "tvos"); e == nil {
		t.Fatal("wrong dimensions")
	}
	invoke(t, 1, "screenshots", "--locale", "../outside", "--json")
	invoke(t, 1, "screenshots", "--appearance", "unknown", "--json")
	invoke(t, 1, "screenshots", "--delay", "-1s", "--json")
}
func TestDuplicateBuild(t *testing.T) {
	root := fixture(t)
	mockApple(t)
	plist := filepath.Join(t.TempDir(), "ExportOptions.plist")
	file(t, plist, `<plist><dict><key>method</key><string>app-store-connect</string></dict></plist>`)
	r := invoke(t, 1, "ship", "--dir", root, "--app", "one", "--export-options", plist, "--execute", "--testflight", "--json")
	if !strings.Contains(r, "already uploaded") {
		t.Fatal(r)
	}
	invoke(t, 0, "ship", "--dir", root, "--app", "one", "--export-options", plist, "--execute", "--testflight", "--build", "11", "--json")
}

func TestOptionalSnapshotLane(t *testing.T) {
	root := fixture(t)
	file(t, root+"/apps/One/fastlane/Snapfile", "")
	file(t, root+"/apps/One/fastlane/framing/Framefile.json", "{}")
	file(t, filepath.Join(filepath.Dir(os.Getenv("TRACE")), "fastlane"), `#!/bin/sh
set -eu
echo "$*" >> "$TRACE"
case "$1" in
snapshot) test "$2" = --output_directory; mkdir -p "$3/en-US"; touch "$3/en-US/home.png";;
frameit) test -f Framefile.json; touch en-US/home_framed.png;;
*) exit 2;;
esac`)
	out := invoke(t, 0, "screenshots", "--app", "one", "--dir", root, "--snapshot", "--frame", "--locale", "de-DE", "--json")
	if !strings.Contains(out, `"frames":1`) || !strings.Contains(read(t, os.Getenv("TRACE")), "--languages de-DE") {
		t.Fatal(out)
	}
	invoke(t, 1, "screenshots", "--frame", "--json")
	invoke(t, 1, "screenshots", "--snapshot", "--device", "Phone", "--json")
	invoke(t, 1, "screenshots", "--dir", root, "--snapshot", "--json")
}
func TestStoreSafety(t *testing.T) {
	root := fixture(t)
	invoke(t, 1, "ship", "--all", "--dir", root, "--execute", "--testflight", "--json")
	invoke(t, 1, "submit", "--json")
	invoke(t, 1, "ship", "--app", "one", "--dir", root, "--build", "1", "--bump", "--json")
	invoke(t, 1, "ship", "--app", "one", "--dir", root, "--wait", "--json")
	invoke(t, 0, "ship", "--app", "one", "--dir", root, "--json")
	invoke(t, 1, "release", "--dir", root, "--app", "one", "--version", "1.0", "--json")
	invoke(t, 1, "sync", "--dir", root, "--app", "one", "--locale", "../bad", "--version", "1.0", "--json")
	invoke(t, 1, "status", "--dir", root, "--app", "one", "--wait", "--json")
	invoke(t, 1, "distribute", "--dir", root, "--app", "one", "--version", "1.0", "--build", "10", "--json")
	if strings.Contains(read(t, os.Getenv("TRACE")), " archive ") {
		t.Fatal("release preview archived")
	}
	mockApple(t)
	if e := os.Chmod(os.Getenv("ASC_API_KEY_PATH"), 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := credentials("", ""); e == nil {
		t.Fatal("readable key accepted")
	}
	if !knownSize(1920, 1080, "tvos") || !knownSize(1440, 900, "macos") || !knownSize(2868, 1320, "ios") || knownSize(120, 120, "ios") {
		t.Fatal("invalid store sizes")
	}
	for _, data := range []string{`{"screens":[]}`, `{"screens":[{"name":"../x"}]}`, `{"screens":[{"name":"x","url":"file:///tmp"}]}`, `{"screens":[{"name":"x"},{"name":"x"}]}`} {
		file(t, root+"/bad.json", data)
		if _, e := screens(root, "bad.json"); e == nil {
			t.Fatal(data)
		}
	}
}
