package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.2.0", "1.1.2", true}, {"v1.1.3", "1.1.2", true}, {"1.1.2", "1.1.2", false},
		{"1.1.1", "1.1.2", false}, {"2.0", "1.9.9", true}, {"1.10.0", "1.9.0", true},
		{"junk", "1.0.0", false}, {"1.0.0", "junk", false}, {"1.2.0-beta", "1.1.0", true},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestPlainNotes(t *testing.T) {
	got := PlainNotes("## What's new\n\n- **Fast** `fix`\n* second\n\n\n```\ncode **x**\n```\n")
	want := "What's new\n\n• Fast fix\n• second\n\ncode **x**"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func server(t *testing.T, zip []byte, sig string, tag string) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"body":"## Hi\n- a","assets":[{"name":%q,"browser_download_url":"%s/zip"},{"name":%q,"browser_download_url":"%s/sig"}]}`,
				tag, AssetZip, srv.URL, AssetSig, srv.URL)
		case "/zip":
			w.Write(zip)
		case "/sig":
			w.Write([]byte(sig))
		default:
			http.NotFound(w, r)
		}
	}))
	return srv
}

func TestCheckAndDownload(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	zip := []byte("PK-fake-archive")
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, zip))
	srv := server(t, zip, sig, "v1.2.0")
	defer srv.Close()
	ctx := context.Background()
	r, err := Check(ctx, srv.Client(), srv.URL, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "1.2.0" || r.Notes != "Hi\n• a" {
		t.Fatalf("bad release %+v", r)
	}
	got, err := Download(ctx, srv.Client(), r, pub)
	if err != nil || string(got) != string(zip) {
		t.Fatalf("download: %v", err)
	}
	// a different key must be rejected
	pub2, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := Download(ctx, srv.Client(), r, pub2); err == nil {
		t.Fatal("foreign key accepted")
	}
}

func TestTamperedArchiveRejected(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte("original")))
	srv := server(t, []byte("tampered"), sig, "v1.2.0")
	defer srv.Close()
	r, err := Check(context.Background(), srv.Client(), srv.URL, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Download(context.Background(), srv.Client(), r, pub); err == nil {
		t.Fatal("tampered archive accepted")
	}
}

func TestNoRelease(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := Check(context.Background(), srv.Client(), srv.URL, "o/r"); err != ErrNoRelease {
		t.Fatalf("got %v", err)
	}
}
