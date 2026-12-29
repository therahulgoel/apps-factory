package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func file(t *testing.T, path, data string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(data), 0700); e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	app := filepath.Join(root, "apps", "One")
	file(t, filepath.Join(root, "apps-factory.json"), `{"apps":{"one":{"dir":"apps/One","scheme":"One","bundle_id":"dev.one","team_id":"TEAM","metadata_file":"meta.json","platform":"ios"},"bad":{"dir":"missing","platform":"tvos"}}}`)
	file(t, filepath.Join(app, "One.xcodeproj", "project.pbxproj"), "")
	file(t, filepath.Join(app, "meta.json"), `{"title":"One"}`)
	file(t, filepath.Join(app, "Info.plist"), `<plist><dict><key>ITSAppUsesNonExemptEncryption</key><false/></dict></plist>`)
	file(t, filepath.Join(app, "PrivacyInfo.xcprivacy"), `<plist><dict><key>NSPrivacyTracking</key><false/></dict></plist>`)
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("TRACE", filepath.Join(bin, "trace"))
	t.Setenv("GITHUB_STEP_SUMMARY", filepath.Join(bin, "summary"))
	file(t, filepath.Join(bin, "xcrun"), `#!/bin/sh
echo "$*" >> "$TRACE"
case "$2" in
list) echo '{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-18-2":[{"name":"Phone","udid":"A","state":"Shutdown"}],"com.apple.CoreSimulator.SimRuntime.tvOS-17-1":[{"name":"TV","udid":"T"}]}}';;
ui) echo light;;
io) cp "$PNG" "$5";;
esac
`)
	file(t, filepath.Join(bin, "swift"), "#!/bin/sh\necho '✔ Test add() passed after 0.001 seconds.'\n")
	file(t, filepath.Join(bin, "xcodebuild"), `#!/bin/sh
set -e
echo "$*" >> "$TRACE"
case "$*" in
*-version*) echo Xcode;exit;;
*-list*) echo '{"project":{"schemes":["One"]},"workspace":{"schemes":["One","Two"]}}';exit;;
*-showBuildSettings*) echo '[{"buildSettings":{"PRODUCT_TYPE":"com.apple.product-type.application","PRODUCT_BUNDLE_IDENTIFIER":"dev.one","DEVELOPMENT_TEAM":"TEAM","CURRENT_PROJECT_VERSION":"10","MARKETING_VERSION":"1.0","SUPPORTED_PLATFORMS":"iphoneos iphonesimulator appletvos"}}]';exit;;
esac
if [ "$1" = -project ];then test -d "$2";fi
while [ $# -gt 0 ]; do
case "$1" in
-archivePath) archive=$2;;
-exportPath) dest=$2;;
-derivedDataPath) dd=$2;;
esac
shift
done
if [ -n "$dest" ];then
 test "$FAIL" != export
 mkdir -p "$dest";touch "$dest/One.ipa";exit
fi
if [ -n "$archive" ];then
 test "$FAIL" != archive
 mkdir -p "$archive"
 echo '<plist><dict><key>CreationDate</key><date>2026-01-01T12:00:00Z</date><key>ApplicationProperties</key><dict><key>Team</key><string>TEAM</string><key>CFBundleIdentifier</key><string>dev.one</string><key>CFBundleShortVersionString</key><string>1.0</string><key>CFBundleVersion</key><string>11</string></dict></dict></plist>' > "$archive/Info.plist"
 exit
fi
case "$FAIL" in
test) echo 'Foo.swift:20: error: XCTAssertEqual failed';echo "Test Case 'Foo.testX' failed";echo '** TEST FAILED **';exit 1;;
build) echo 'Foo.swift:20: error: missing return';echo '** BUILD FAILED **';exit 1;;
sleep) sleep 15;;
esac
prod="$dd/Build/Products/Debug-iphonesimulator/One.app"
mkdir -p "$prod";echo '<plist><dict><key>CFBundleIdentifier</key><string>dev.one</string></dict></plist>' > "$prod/Info.plist"
echo "Test Case 'Foo.testX' passed"
`)
	if _, e := output(root, "git", "init", "-q"); e != nil {
		t.Fatal(e)
	}
	if _, e := output(root, "git", "add", "."); e != nil {
		t.Fatal(e)
	}
	if _, e := output(root, "git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture"); e != nil {
		t.Fatal(e)
	}
	return root
}
func read(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	f, e := os.CreateTemp(t.TempDir(), "stdout")
	if e != nil {
		t.Fatal(e)
	}
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old; f.Close() }()
	got := cli(args)
	f.Seek(0, 0)
	b, _ := io.ReadAll(f)
	if got != want {
		t.Fatalf("%v got %d wanted %d: %s", args, got, want, b)
	}
	if strings.Contains(strings.Join(args, " "), "--json") && !json.Valid(b) {
		t.Fatalf("bad JSON: %s", b)
	}
	return string(b)
}
func TestPipeline(t *testing.T) {
	root := fixture(t)
	app := filepath.Join(root, "apps", "One")
	cwd, _ := os.Getwd()
	rel, _ := filepath.Rel(cwd, root)
	for _, cmd := range []string{"apps", "preflight", "verify", "clean"} {
		args := []string{cmd, "--dir", rel, "--json"}
		if cmd != "apps" {
			args = append(args, "--app", "one")
		}
		if cmd == "verify" {
			args = append(args, "--skip-sim", "--preflight", "--isolate")
		}
		invoke(t, 0, args...)
	}
	for _, cmd := range []string{"doctor", "detect", "ship"} {
		invoke(t, 0, cmd, "--dir", app, "--json")
	}
	invoke(t, 1, "doctor", "--dir", app, "--release", "--json")
	invoke(t, 1, "verify", "--dir", root, "--all", "--skip-sim", "--json")
	invoke(t, 1, "verify", "--dir", root, "--all", "--app", "one", "--json")
	invoke(t, 1, "preflight", "--dir", root, "--app", "one", "--strict", "--json")
	invoke(t, 1, "preflight", "--dir", root, "--all", "--json")
	invoke(t, 1, "verify", "--dir", root, "--app", "other", "--json")
	invoke(t, 1, "preflight", "--dir", root+"/missing", "--json")
	invoke(t, 0, "init", "--dir", t.TempDir(), "--json")
	invoke(t, 0, "version", "--json")
	invoke(t, 1, "bogus", "--json")
	invoke(t, 1, "verify", "--invalid", "--json")
	file(t, app+"/meta.json", `{"title":"1234567890123456789012345678901"}`)
	out := invoke(t, 1, "verify", "--dir", rel, "--app", "one", "--preflight", "--skip-sim", "--ci", "--json")
	var r VerifyReport
	if e := json.Unmarshal([]byte(out), &r); e != nil || r.Success || r.Preflight == nil || r.Preflight.Passed || !strings.Contains(read(t, os.Getenv("GITHUB_STEP_SUMMARY")), "FAIL") || !strings.Contains(read(t, r.Artifacts+"/report.json"), `"success": false`) {
		t.Fatal(out)
	}
	invoke(t, 1, "verify", "--dir", root, "--app", "one", "--skip-sim", "--preflight")
	invoke(t, 0, "clean", "--dir", root, "--all")
}
func TestConcurrentIsolation(t *testing.T) {
	root := fixture(t)
	app := root + "/apps/One"
	ch := make(chan VerifyReport, 2)
	for i := 0; i < 2; i++ {
		go func() {
			r, _ := RunVerify(VerifyOptions{Dir: app, Isolate: true, SkipSim: true, SkipTests: true})
			ch <- r
		}()
	}
	a, b := <-ch, <-ch
	if !a.Success || !b.Success || !a.Isolated || !b.Isolated || a.Artifacts == b.Artifacts || a.TestsOK || a.Tests != "skipped" {
		t.Fatalf("%+v %+v", a, b)
	}
	if _, e := RunVerify(VerifyOptions{Dir: t.TempDir(), Isolate: true}); e == nil {
		t.Fatal("isolation fell back")
	}
}
func TestFailuresAndScreens(t *testing.T) {
	app := fixture(t) + "/apps/One"
	for _, stage := range []string{"build", "test"} {
		t.Setenv("FAIL", stage)
		r, e := RunVerify(VerifyOptions{Dir: app, SkipSim: true})
		if r.Success || e == nil || r.BuildOK != (stage == "test") {
			t.Fatal(r)
		}
	}
	t.Setenv("FAIL", "sleep")
	invoke(t, 1, "verify", "--timeout", "250ms", "--dir", app, "--skip-sim", "--json")
	t.Setenv("FAIL", "")
	f, _ := os.CreateTemp(t.TempDir(), "png")
	if e := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 2))); e != nil {
		t.Fatal(e)
	}
	f.Close()
	t.Setenv("PNG", f.Name())
	r, e := RunVerify(VerifyOptions{Dir: app, Device: "Phone", OS: "18.2", AllDevices: true})
	if e != nil || r.ScreenshotPath == "" || !strings.Contains(read(t, os.Getenv("TRACE")), "launch --terminate-running-process A dev.one") {
		t.Fatal(e, r)
	}
	for _, args := range [][]string{{"--udid", "missing"}, {"--platform", "macos", "--device", "Phone"}, {"--udid", "A", "--device", "Phone"}} {
		invoke(t, 1, append([]string{"verify", "--dir", app, "--json"}, args...)...)
	}
	file(t, app+"/A.xcworkspace/contents", "")
	invoke(t, 1, "ship", "--dir", app, "--json")
	invoke(t, 0, "verify", "--dir", app, "--scheme", "One", "--platform", "tvos", "--skip-sim")
}
func TestShipExecution(t *testing.T) {
	app := fixture(t) + "/apps/One"
	plist := filepath.Join(t.TempDir(), "ExportOptions.plist")
	file(t, plist, `<plist><dict><key>method</key><string>app-store-connect</string></dict></plist>`)
	o := ShipOptions{Dir: app, Execute: true, ExportOptions: plist, TeamID: "TEAM", BundleID: "dev.one"}
	for _, stage := range []string{"build", "archive", "export", ""} {
		t.Setenv("FAIL", stage)
		p, e := RunShip(o)
		if (e == nil) != (stage == "") || p.Success != (stage == "") {
			t.Fatalf("%s: %+v %v", stage, p, e)
		}
	}
	trace := read(t, os.Getenv("TRACE"))
	if strings.Contains(trace, "agvtool") || !strings.Contains(trace, "CURRENT_PROJECT_VERSION=11") {
		t.Fatal(trace)
	}
	o.Upload = true
	t.Setenv("ASC_API_KEY_PATH", "")
	if _, e := RunShip(o); e == nil {
		t.Fatal("upload without key")
	}
	t.Setenv("ASC_API_KEY_ID", "fake")
	t.Setenv("ASC_API_ISSUER_ID", "fake")
	t.Setenv("ASC_API_KEY_PATH", plist)
	if _, e := RunShip(o); e == nil {
		t.Fatal("malformed key accepted")
	}
	mockApple(t)
	p, e := RunShip(o)
	if e != nil || !p.Uploaded {
		t.Fatal(p, e)
	}
	o.TeamID = "wrong"
	if _, e := RunShip(o); e == nil {
		t.Fatal("team mismatch")
	}
	o.ExportOptions = "missing"
	if _, e := RunShip(o); e == nil {
		t.Fatal("missing plist")
	}
}
func TestHostAndPreflight(t *testing.T) {
	fixture(t)
	root := t.TempDir()
	file(t, root+"/Package.swift", "")
	invoke(t, 0, "verify", "--dir", root, "--json")
	invoke(t, 1, "verify", "--dir", root, "--platform", "ios", "--json")
	invoke(t, 0, "verify", "--dir", root, "--skip-tests")
	for _, s := range []string{"null", "{", fmt.Sprintf(`{"keywords":"%s"}`, strings.Repeat("字", 40))} {
		file(t, root+"/meta", s)
		if preflight(root, "meta", "", false).Passed {
			t.Fatal(s)
		}
	}
	if validURL("https://") || !validURL("https://example.org/privacy") {
		t.Fatal("URL")
	}
	file(t, root+"/Info.plist", "invalid")
	if RunPreflight(root, "").Passed {
		t.Fatal("malformed plist")
	}
}

func TestPrivacyAndOutputFailures(t *testing.T) {
	root := t.TempDir()
	if RunPreflight(root, "").Passed {
		t.Fatal("empty directory passed")
	}
	if validPrivacyItem("NSPrivacyAccessedAPITypes", map[string]any{}) || !validPrivacyItem("NSPrivacyTrackingDomains", "example.org") {
		t.Fatal("invalid declaration")
	}
	file(t, root+"/Info.plist", `<plist><dict><key>ITSAppUsesNonExemptEncryption</key><false/></dict></plist>`)
	file(t, root+"/PrivacyInfo.xcprivacy", `<plist><dict><key>NSPrivacyAccessedAPITypes</key><array><dict/></array></dict></plist>`)
	if RunPreflight(root, "").Passed {
		t.Fatal("malformed reason API passed")
	}
	app := fixture(t) + "/apps/One"
	t.Setenv("GITHUB_STEP_SUMMARY", root)
	r, e := RunVerify(VerifyOptions{Dir: app, SkipSim: true, CIMode: true})
	if e == nil || r.Success || !strings.Contains(read(t, r.Artifacts+"/report.json"), `"success": false`) {
		t.Fatal(r, e)
	}
	active, e := runDir(app)
	if e != nil {
		t.Fatal(e)
	}
	file(t, app+"/.apps-factory/manual/file", "keep")
	if e = CleanArtifacts(app); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(active); e != nil {
		t.Fatal(e)
	}
	if read(t, app+"/.apps-factory/manual/file") != "keep" {
		t.Fatal("unowned directory removed")
	}
}

func TestWallSubmission(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	trace := filepath.Join(bin, "request")
	t.Setenv("TRACE", trace)
	file(t, filepath.Join(bin, "gh"), `#!/bin/sh
echo "$*" >> "$TRACE"
echo https://github.com/therahulgoel/apps-factory/issues/7`)
	run := func(code int, id string, flags ...string) string {
		return invoke(t, code, append([]string{"apps", "wall", "submit", "--json", "--app", id}, flags...)...)
	}
	for _, id := range []string{"APP_ID", "0", "-1", "dev.app", "12/34"} {
		run(1, id, "--confirm")
	}
	if !strings.Contains(run(0, "123"), `"submitted":false`) {
		t.Fatal("missing preview")
	}
	if _, err := os.Stat(trace); !os.IsNotExist(err) {
		t.Fatal("unexpected request")
	}
	if !strings.Contains(run(0, "123", "--confirm"), `"submitted":true`) {
		t.Fatal("not submitted")
	}
	request := read(t, trace)
	if !strings.Contains(request, "POST repos/therahulgoel/apps-factory/issues") || !strings.Contains(request, "https://apps.apple.com/app/id123") {
		t.Fatal(request)
	}
	file(t, filepath.Join(bin, "gh"), "#!/bin/sh\nexit 1\n")
	run(1, "123", "--confirm")
}
