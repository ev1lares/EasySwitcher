// Package updater checks GitHub Releases for a newer version and verifies the
// downloaded archive with an Ed25519 signature. It has no Windows-specific
// code so it can be tested anywhere.
package updater

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	// AssetZip and AssetSig are the file names attached to a release.
	AssetZip = "EasySwitcher-update.zip"
	AssetSig = "EasySwitcher-update.zip.sig"

	maxAPI = 1 << 20  // release JSON
	maxZip = 64 << 20 // update archive
	maxSig = 4 << 10
)

// Release is what the application needs to know about the latest release.
type Release struct {
	Version string // without leading "v"
	Notes   string // plain-text changelog
	ZipURL  string
	SigURL  string
}

type ghRelease struct {
	Tag        string `json:"tag_name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// ErrNoRelease means the repository has no usable release.
var ErrNoRelease = errors.New("нет подходящего релиза")

// Check fetches the latest release of owner/repo from the API at base
// (normally https://api.github.com).
func Check(ctx context.Context, c *http.Client, base, repo string) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "EasySwitcher-updater")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub ответил: %s", resp.Status)
	}
	var g ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAPI)).Decode(&g); err != nil {
		return nil, err
	}
	if g.Draft || g.Prerelease {
		return nil, ErrNoRelease
	}
	r := &Release{Version: strings.TrimPrefix(strings.TrimSpace(g.Tag), "v"), Notes: PlainNotes(g.Body)}
	for _, a := range g.Assets {
		switch a.Name {
		case AssetZip:
			r.ZipURL = a.URL
		case AssetSig:
			r.SigURL = a.URL
		}
	}
	if r.Version == "" || r.ZipURL == "" || r.SigURL == "" {
		return nil, ErrNoRelease
	}
	if _, ok := parseVersion(r.Version); !ok {
		return nil, ErrNoRelease
	}
	return r, nil
}

func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Newer reports whether version a is strictly newer than b.
func Newer(a, b string) bool {
	va, ok1 := parseVersion(a)
	vb, ok2 := parseVersion(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// PlainNotes turns a Markdown release body into plain lines for the window.
func PlainNotes(md string) string {
	var out []string
	inCode := false
	blank := false
	for _, ln := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "```") {
			inCode = !inCode
			continue
		}
		if !inCode {
			t = strings.TrimLeft(t, "#")
			t = strings.TrimSpace(t)
			if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
				t = "• " + strings.TrimSpace(t[2:])
			}
			for _, m := range []string{"**", "__", "`"} {
				t = strings.ReplaceAll(t, m, "")
			}
		}
		if t == "" {
			if !blank && len(out) > 0 {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, t)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

func get(ctx context.Context, c *http.Client, url string, limit int64) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://127.0.0.1") && !strings.HasPrefix(url, "http://localhost") {
		return nil, errors.New("небезопасная ссылка")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "EasySwitcher-updater")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("загрузка: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("файл слишком большой")
	}
	return b, nil
}

// Verify checks sig (base64 of a raw Ed25519 signature) over data.
func Verify(data, sig []byte, pub ed25519.PublicKey) error {
	if len(pub) != ed25519.PublicKeySize {
		return errors.New("неверный открытый ключ")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize {
		return errors.New("неверная подпись")
	}
	if !ed25519.Verify(pub, data, raw) {
		return errors.New("подпись не совпала: файл подделан или повреждён")
	}
	return nil
}

// Download fetches the archive and its signature and returns the archive only
// if the signature is valid.
func Download(ctx context.Context, c *http.Client, r *Release, pub ed25519.PublicKey) ([]byte, error) {
	sig, err := get(ctx, c, r.SigURL, maxSig)
	if err != nil {
		return nil, err
	}
	zip, err := get(ctx, c, r.ZipURL, maxZip)
	if err != nil {
		return nil, err
	}
	if err := Verify(zip, sig, pub); err != nil {
		return nil, err
	}
	return zip, nil
}
