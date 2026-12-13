package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestTarget(t *testing.T) {
	for goos, want := range map[string]string{"linux/amd64": "x86_64-unknown-linux-gnu", "darwin/arm64": "aarch64-apple-darwin"} {
		var os_, arch string
		for i := range goos {
			if goos[i] == '/' {
				os_, arch = goos[:i], goos[i+1:]
			}
		}
		if got, err := target(os_, arch); err != nil || got != want {
			t.Errorf("%s: %q %v", goos, got, err)
		}
	}
	if _, err := target("plan9", "386"); err == nil {
		t.Error("unsupported platform should fail")
	}
	if got := archiveName("0.6.8", "aarch64-apple-darwin"); got != "ferogram-ffi-0.6.8-aarch64-apple-darwin.tar.gz" {
		t.Errorf("archive name %q", got)
	}
}

func TestWanted(t *testing.T) {
	cases := map[string]string{
		"ferogram-ffi-0.6.8-x/lib/libferogram_ffi.so": "lib/libferogram_ffi.so",
		"ferogram-ffi-0.6.8-x/include/ferogram.h":     "include/ferogram.h",
		"ferogram-ffi-0.6.8-x/README.md":              "",
		"../../etc/passwd":                            "",
		"ferogram-ffi-0.6.8-x/lib/../../../evil.so":   "",
		"ferogram-ffi-0.6.8-x/lib/":                   "",
	}
	for in, want := range cases {
		if got := wanted(in); got != want {
			t.Errorf("wanted(%q) = %q, want %q", in, got, want)
		}
	}
}

func makeTarGz(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"pkg/lib/libferogram_ffi.so": "binary",
		"pkg/include/ferogram.h":     "header",
		"pkg/README.md":              "docs",
	} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	p := filepath.Join(t.TempDir(), "ferogram-ffi-0.0.0-x.tar.gz")
	os.WriteFile(p, buf.Bytes(), 0o644)
	return p
}

func TestFetchTarGz(t *testing.T) {
	dir := t.TempDir()
	n, err := fetch(makeTarGz(t), dir)
	if err != nil || n != 2 {
		t.Fatalf("fetch: %d %v", n, err)
	}
	for rel, want := range map[string]string{"lib/libferogram_ffi.so": "binary", "include/ferogram.h": "header"} {
		got, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil || string(got) != want {
			t.Errorf("%s: %q %v", rel, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); err == nil {
		t.Error("README must not be extracted")
	}
}

func TestFetchZip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ferogram-ffi-0.0.0-x.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("pkg/lib/ferogram_ffi.dll")
	w.Write([]byte("dll"))
	zw.Close()
	f.Close()
	dir := t.TempDir()
	if n, err := fetch(p, dir); err != nil || n != 1 {
		t.Fatalf("fetch zip: %d %v", n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "lib", "ferogram_ffi.dll")); string(b) != "dll" {
		t.Fatalf("dll content %q", b)
	}
}

func TestFetchMissingFile(t *testing.T) {
	if _, err := fetch(filepath.Join(t.TempDir(), "nope.tar.gz"), t.TempDir()); err == nil {
		t.Fatal("missing archive should fail")
	}
}
