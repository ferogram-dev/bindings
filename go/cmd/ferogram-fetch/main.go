// Command ferogram-fetch downloads the prebuilt native library for this platform
// from a ferogram GitHub release and prints the environment cgo needs.
//
//	go run github.com/ferogram-dev/bindings/go/cmd/ferogram-fetch -version 0.6.8
//	eval "$(go run .../ferogram-fetch -version 0.6.8 -env)"
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

func target(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "x86_64-unknown-linux-gnu", nil
	case "linux/arm64":
		return "aarch64-unknown-linux-gnu", nil
	case "darwin/amd64":
		return "x86_64-apple-darwin", nil
	case "darwin/arm64":
		return "aarch64-apple-darwin", nil
	}
	return "", fmt.Errorf("no prebuilt library for %s/%s; build it with cargo (see the README)", goos, goarch)
}

func archiveName(version, target string) string {
	return fmt.Sprintf("ferogram-ffi-%s-%s.tar.gz", version, target)
}

// wanted maps an archive entry to its place under dir, or "" to skip it.
func wanted(name string) string {
	parts := strings.Split(path.Clean(name), "/")
	for i, p := range parts {
		if (p == "lib" || p == "include") && i+1 < len(parts) {
			return path.Join(p, path.Base(name))
		}
	}
	return ""
}

func extractTarGz(r io.Reader, dir string) (int, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		rel := wanted(h.Name)
		if h.Typeflag != tar.TypeReg || rel == "" {
			continue
		}
		if err := write(filepath.Join(dir, filepath.FromSlash(rel)), tr); err != nil {
			return n, err
		}
		n++
	}
}

func extractZip(file, dir string) (int, error) {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		rel := wanted(f.Name)
		if f.FileInfo().IsDir() || rel == "" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return n, err
		}
		err = write(filepath.Join(dir, filepath.FromSlash(rel)), rc)
		rc.Close()
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func write(dest string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func open(src string) (*os.File, error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		resp, err := http.Get(src)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: %s", src, resp.Status)
		}
		tmp, err := os.CreateTemp("", "ferogram-*")
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(tmp, resp.Body); err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
			return nil, err
		}
		_, err = tmp.Seek(0, io.SeekStart)
		return tmp, err
	}
	return os.Open(strings.TrimPrefix(src, "file://"))
}

func fetch(src, dir string) (int, error) {
	f, err := open(src)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if strings.HasSuffix(src, ".zip") {
		return extractZip(f.Name(), dir)
	}
	return extractTarGz(f, dir)
}

func main() {
	version := flag.String("version", "0.6.8", "ferogram-ffi version")
	repo := flag.String("repo", "ferogram-dev/bindings", "GitHub repository that hosts the release")
	dir := flag.String("dir", "ferogram-native", "where to put lib/ and include/")
	url := flag.String("url", "", "archive URL or file path (overrides the release lookup)")
	printEnv := flag.Bool("env", false, "print only shell exports")
	flag.Parse()

	src := *url
	if src == "" {
		t, err := target(runtime.GOOS, runtime.GOARCH)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		src = fmt.Sprintf("https://github.com/%s/releases/download/native-v%s/%s", *repo, *version, archiveName(*version, t))
	}
	if !*printEnv {
		fmt.Fprintln(os.Stderr, "downloading", src)
	}
	n, err := fetch(src, *dir)
	if err == nil && n == 0 {
		err = fmt.Errorf("%s holds no lib/ or include/ files", src)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ferogram-fetch:", err)
		os.Exit(1)
	}
	abs, _ := filepath.Abs(filepath.Join(*dir, "lib"))
	ld := "LD_LIBRARY_PATH"
	if runtime.GOOS == "darwin" {
		ld = "DYLD_LIBRARY_PATH"
	}
	if !*printEnv {
		fmt.Fprintf(os.Stderr, "installed %d files into %s\n\n", n, *dir)
	}
	fmt.Printf("export CGO_LDFLAGS=\"-L%s\"\nexport %s=\"%s\"\n", abs, ld, abs)
}
