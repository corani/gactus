// Command bootstrap fetches the pinned WASM engine and embedded model.
// Invoked by go generate from the repository root.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const runtimeBase = "https://huggingface.co/Cactus-Compute/cactus/resolve/1a028f5a3972b67dd8d8752f882113d475e7ec4c/releases/4.0.0/"
const modelBase = "https://huggingface.co/Cactus-Compute/mirage/resolve/3d03cee88c0acbe4e71b94b567ab14e6e55f40c9/"

type artifact struct{ path, url, hash string }

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bootstrap:", err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := os.Stat("go.mod"); err != nil {
		return fmt.Errorf("run from the repository root: %w", err)
	}
	artifacts := []artifact{
		{"internal/mirage/assets/cactus.wasm", runtimeBase + "wasm/cactus.wasm", "4198b30795ded7739fe6c9e80bf26d5a844767c081574d40c8dc0487cde8b4b6"},
		{"internal/mirage/assets/mirage.cact", modelBase + "mirage.cact", "4249a0f7515272ff76b9414bec17d7e7daf84b15b66c7fb4f17fce1e66f9f237"},
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	for _, a := range artifacts {
		if err := download(client, a); err != nil {
			return err
		}
	}
	return nil
}

func download(client *http.Client, a artifact) error {
	if f, err := os.Open(a.path); err == nil {
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err == nil && hex.EncodeToString(h.Sum(nil)) == a.hash {
			return nil
		}
	}
	fmt.Fprintln(os.Stderr, "Downloading", a.path)
	if err := os.MkdirAll(filepath.Dir(a.path), 0755); err != nil {
		return err
	}
	resp, err := client.Get(a.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %s", a.url, resp.Status)
	}
	f, err := os.CreateTemp(filepath.Dir(a.path), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	// All pinned artifacts are below 22 MB. Bound unexpected responses.
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if n >= 32<<20 || hex.EncodeToString(h.Sum(nil)) != a.hash {
		return fmt.Errorf("SHA-256 mismatch for %s", a.path)
	}
	if err = f.Chmod(0644); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), a.path)
}
