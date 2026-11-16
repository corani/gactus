package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadIntegrityAndCache(t *testing.T) {
	body := "verified model"
	calls := 0
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	path := filepath.Join(t.TempDir(), "model")
	a := artifact{path, "https://example.test/model", fmt.Sprintf("%x", sha256.Sum256([]byte(body)))}
	if err := download(client, a); err != nil {
		t.Fatal(err)
	}
	if err := download(client, a); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("valid cache downloaded again: %d calls", calls)
	}
	// A corrupt cached file must be replaced after verifying a fresh download.
	if err := os.WriteFile(path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := download(client, a); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("corrupt cache was reused")
	}
	// A bad response must not replace a preexisting file or leave a partial file.
	a.hash = strings.Repeat("0", 64)
	body = "tampered"
	if err := download(client, a); err == nil {
		t.Fatal("bad checksum accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "verified model" {
		t.Fatalf("cache damaged: %q %v", got, err)
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 1 {
		t.Fatalf("temporary files not cleaned up: %v %v", files, err)
	}
}

func TestDownloadHTTPError(t *testing.T) {
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("missing"))}, nil
	})}
	path := filepath.Join(t.TempDir(), "model")
	if err := download(client, artifact{path, "https://example.test/model", ""}); err == nil {
		t.Fatal("HTTP error accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("failed download created file: %v", err)
	}
}
