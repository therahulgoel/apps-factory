package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const appleAPI = "https://api.appstoreconnect.apple.com"

type connectClient struct {
	keyID, issuer, path string
	key                 *ecdsa.PrivateKey
	appID, platform     string
}
type resource struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Attributes struct {
		StoreVersion string `json:"versionString"`
		StoreState   string `json:"appStoreState"`
		Bundle       string `json:"bundleId"`
		Version      string `json:"version"`
		Platform     string `json:"platform"`
		State        string `json:"processingState"`
		Name         string `json:"name"`
		Expired      bool   `json:"expired"`
	} `json:"attributes"`
	Relationships struct {
		Build struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"build"`
		PreRelease struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"preReleaseVersion"`
	} `json:"relationships"`
}
type applePage struct {
	Data     []resource `json:"data"`
	Included []resource `json:"included"`
	Links    struct {
		Next string `json:"next"`
	} `json:"links"`
}
type appleBuild struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Number  string `json:"build"`
	State   string `json:"processing_state"`
	Expired bool   `json:"expired"`
}

func credentials(keyID, issuer string) (*connectClient, error) {
	if keyID == "" {
		keyID = os.Getenv("ASC_API_KEY_ID")
	}
	if issuer == "" {
		issuer = os.Getenv("ASC_API_ISSUER_ID")
	}
	path := os.Getenv("ASC_API_KEY_PATH")
	if keyID == "" || issuer == "" || !filepath.IsAbs(path) {
		return nil, errors.New("set ASC_API_KEY_ID, ASC_API_ISSUER_ID and absolute ASC_API_KEY_PATH for a team key")
	}
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 65536 {
		return nil, errors.New("cannot read a regular App Store Connect .p8 file")
	}
	if st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private key is accessible to others. Set permissions to 600")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("expected a PEM .p8 key")
	}
	k, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	if e != nil {
		return nil, errors.New("invalid PKCS#8 key")
	}
	key, ok := k.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("expected an App Store Connect P-256 team key")
	}
	return &connectClient{keyID: keyID, issuer: issuer, path: path, key: key}, nil
}
func (c *connectClient) token() (string, error) {
	enc := base64.RawURLEncoding.EncodeToString
	now := time.Now().Unix()
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": c.keyID, "typ": "JWT"})
	body, _ := json.Marshal(map[string]any{"iss": c.issuer, "iat": now - 5, "exp": now + 600, "aud": "appstoreconnect-v1"})
	prefix := enc(header) + "." + enc(body)
	digest := sha256.Sum256([]byte(prefix))
	r, s, e := ecdsa.Sign(rand.Reader, c.key, digest[:])
	if e != nil {
		return "", e
	}
	var sig [64]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return prefix + "." + enc(sig[:]), nil
}
func (c *connectClient) request(method, target string, payload any) (applePage, error) {
	var page applePage
	if !strings.HasPrefix(target, appleAPI+"/v1/") {
		return page, errors.New("unexpected Apple API URL")
	}
	var reader io.Reader
	if payload != nil {
		data, e := json.Marshal(payload)
		if e != nil {
			return page, e
		}
		reader = bytes.NewReader(data)
	}
	req, e := http.NewRequestWithContext(runContext, method, target, reader)
	if e != nil {
		return page, e
	}
	token, e := c.token()
	if e != nil {
		return page, e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return page, e
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var problem struct{ Errors []struct{ Code string } }
		_ = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&problem)
		code := ""
		if len(problem.Errors) > 0 {
			code = problem.Errors[0].Code
		}
		return page, fmt.Errorf("App Store Connect %s %s returned HTTP %d %s", method, req.URL.Path, res.StatusCode, code)
	}
	if method == "GET" {
		e = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&page)
	}
	return page, e
}
func (c *connectClient) selectApp(a AppConfig) error {
	if a.BundleID == "" || !isValidPlatform(a.Platform) {
		return errors.New("set manifest bundle_id and platform")
	}
	c.platform = strings.ToUpper(a.Platform)
	if a.Platform == "macos" {
		c.platform = "MAC_OS"
	} else if a.Platform == "tvos" {
		c.platform = "TV_OS"
	}
	p, e := c.request("GET", appleAPI+"/v1/apps?filter%5BbundleId%5D="+url.QueryEscape(a.BundleID), nil)
	if e != nil {
		return e
	}
	if len(p.Data) != 1 || p.Data[0].ID == "" || p.Data[0].Attributes.Bundle != a.BundleID {
		return fmt.Errorf("expected one accessible app matching %s", a.BundleID)
	}
	c.appID = p.Data[0].ID
	return nil
}
func (c *connectClient) builds(version, number string, latest bool) ([]appleBuild, error) {
	q := url.Values{"filter[app]": {c.appID}, "include": {"preReleaseVersion"}, "sort": {"-uploadedDate"}, "limit": {"200"}}
	if version != "" {
		q.Set("filter[preReleaseVersion.version]", version)
	}
	if number != "" {
		q.Set("filter[version]", number)
	}
	next := appleAPI + "/v1/builds?" + q.Encode()
	var matches []appleBuild
	for next != "" {
		p, e := c.request("GET", next, nil)
		if e != nil {
			return nil, e
		}
		versions := map[string]resource{}
		for _, v := range p.Included {
			if v.Type == "preReleaseVersions" {
				versions[v.ID] = v
			}
		}
		for _, b := range p.Data {
			v, ok := versions[b.Relationships.PreRelease.Data.ID]
			if !ok || v.Attributes.Platform == "" || b.ID == "" {
				return nil, errors.New("Apple response missing build or platform information")
			}
			if v.Attributes.Platform != c.platform || version != "" && v.Attributes.Version != version || number != "" && b.Attributes.Version != number {
				continue
			}
			matches = append(matches, appleBuild{b.ID, v.Attributes.Version, b.Attributes.Version, b.Attributes.State, b.Attributes.Expired})
			if latest {
				return matches, nil
			}
		}
		next = p.Links.Next
	}
	return matches, nil
}
func (c *connectClient) status(version, number string, wait bool) (appleBuild, error) {
	for {
		list, e := c.builds(version, number, true)
		if e != nil {
			return appleBuild{}, e
		}
		if len(list) > 0 {
			b := list[0]
			if b.State == "FAILED" || b.State == "INVALID" || b.Expired {
				return b, fmt.Errorf("build %s (%s) state %s, expired %t", b.Version, b.Number, b.State, b.Expired)
			}
			if !wait || b.State == "VALID" {
				return b, nil
			}
		} else if !wait {
			return appleBuild{}, errors.New("no matching build visible in App Store Connect")
		}
		select {
		case <-runContext.Done():
			return appleBuild{}, runContext.Err()
		case <-time.After(15 * time.Second):
		}
	}
}
func (c *connectClient) distribute(b appleBuild, group string) error {
	if b.State != "VALID" || b.Expired {
		return errors.New("a processed, unexpired build is required")
	}
	q := url.Values{"filter[app]": {c.appID}, "filter[name]": {group}}
	p, e := c.request("GET", appleAPI+"/v1/betaGroups?"+q.Encode(), nil)
	if e != nil {
		return e
	}
	if len(p.Data) != 1 || p.Data[0].Attributes.Name != group || p.Data[0].ID == "" {
		return errors.New("expected one matching TestFlight group")
	}
	_, e = c.request("POST", appleAPI+"/v1/betaGroups/"+url.PathEscape(p.Data[0].ID)+"/relationships/builds", map[string]any{"data": []map[string]string{{"type": "builds", "id": b.ID}}})
	return e
}

// Only request a manual release when the approved version references the exact build.
func (c *connectClient) release(b appleBuild) error {
	q := url.Values{"filter[platform]": {c.platform}, "filter[versionString]": {b.Version}, "include": {"build"}}
	p, e := c.request("GET", appleAPI+"/v1/apps/"+url.PathEscape(c.appID)+"/appStoreVersions?"+q.Encode(), nil)
	if e != nil {
		return e
	}
	if len(p.Data) != 1 {
		return errors.New("expected one approved store version")
	}
	v := p.Data[0]
	if v.ID == "" || v.Attributes.Platform != c.platform || v.Attributes.StoreVersion != b.Version || v.Attributes.StoreState != "PENDING_DEVELOPER_RELEASE" || v.Relationships.Build.Data.ID != b.ID {
		return errors.New("selected build is not awaiting manual release for this platform and version")
	}
	ref := map[string]string{"type": "appStoreVersions", "id": v.ID}
	_, e = c.request("POST", appleAPI+"/v1/appStoreVersionReleaseRequests", map[string]any{"data": map[string]any{"type": "appStoreVersionReleaseRequests", "relationships": map[string]any{"appStoreVersion": map[string]any{"data": ref}}}})
	return e
}
