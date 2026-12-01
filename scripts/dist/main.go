// Command dist packages standalone release archives for linux/amd64 and windows/amd64.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type target struct {
	goos   string
	goarch string
	ext    string
}

var targets = []target{
	{goos: "linux", goarch: "amd64", ext: ""},
	{goos: "windows", goarch: "amd64", ext: ".exe"},
}

func main() {
	version := flag.String("version", "dev", "release version string")
	outDir := flag.String("out", "dist", "output directory for release zips")
	flag.Parse()

	if err := run(*version, *outDir); err != nil {
		fmt.Fprintf(os.Stderr, "dist: %v\n", err)
		os.Exit(1)
	}
}

func run(version, outDir string) error {
	if _, err := os.Stat(filepath.Join("internal", "client", "webdist", "index.html")); err != nil {
		return fmt.Errorf("missing internal/client/webdist/index.html (run make web first): %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	safeVer := strings.ReplaceAll(strings.TrimSpace(version), "/", "-")
	if safeVer == "" {
		safeVer = "dev"
	}
	ldflags := fmt.Sprintf("-s -w -X main.version=%s", version)

	for _, t := range targets {
		stageDir, err := os.MkdirTemp("", "blindcart-dist-*")
		if err != nil {
			return fmt.Errorf("create stage dir: %w", err)
		}
		err = buildTargetZip(t, safeVer, ldflags, stageDir, outDir)
		_ = os.RemoveAll(stageDir)
		if err != nil {
			return err
		}
	}
	return nil
}

func buildTargetZip(t target, safeVer, ldflags, stageDir, outDir string) error {
	serverBin := filepath.Join(stageDir, "server"+t.ext)
	clientBin := filepath.Join(stageDir, "client"+t.ext)

	if err := goBuild(t, ldflags, serverBin, "./cmd/server"); err != nil {
		return err
	}
	if err := goBuild(t, ldflags, clientBin, "./cmd/client"); err != nil {
		return err
	}

	zipName := fmt.Sprintf("blindcart_%s_%s_%s.zip", safeVer, t.goos, t.goarch)
	zipPath := filepath.Join(outDir, zipName)
	tmpZip := zipPath + ".tmp"
	f, err := os.Create(tmpZip)
	if err != nil {
		return fmt.Errorf("create %s: %w", zipName, err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tmpZip)
		}
	}()

	zw := zip.NewWriter(f)
	if err := addFileToZip(zw, serverBin, "server"+t.ext, 0o755); err != nil {
		return err
	}
	if err := addFileToZip(zw, clientBin, "client"+t.ext, 0o755); err != nil {
		return err
	}
	if err := addFileToZip(zw, ".env.example", ".env", 0o644); err != nil {
		return err
	}
	if err := addFileToZip(zw, filepath.Join("config", "profiles.yaml"), "config/profiles.yaml", 0o644); err != nil {
		return err
	}
	if err := addFileToZip(zw, filepath.Join("data", "catalog.json"), "data/catalog.json", 0o644); err != nil {
		return err
	}
	if err := addFileToZip(zw, filepath.Join("data", "discounts.json"), "data/discounts.json", 0o644); err != nil {
		return err
	}
	if err := addBytesToZip(zw, []byte(quickstartText(safeVer, t.ext)), "README.txt", 0o644); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("finalize zip %s: %w", zipName, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close zip %s: %w", zipName, err)
	}
	if err := os.Rename(tmpZip, zipPath); err != nil {
		return fmt.Errorf("rename zip %s: %w", zipName, err)
	}
	cleanup = false
	fmt.Printf("wrote %s\n", zipPath)
	return nil
}

func goBuild(t target, ldflags, outPath, pkg string) error {
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", outPath, pkg)
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+t.goos,
		"GOARCH="+t.goarch,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build %s (%s/%s): %w\n%s", pkg, t.goos, t.goarch, err, out)
	}
	return nil
}

func addFileToZip(zw *zip.Writer, srcPath, dstName string, mode fs.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", srcPath, err)
	}
	defer func() { _ = src.Close() }()

	info, err := src.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", srcPath, err)
	}
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return fmt.Errorf("zip header %s: %w", dstName, err)
	}
	hdr.Name = dstName
	hdr.Method = zip.Deflate
	hdr.SetMode(mode)

	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return fmt.Errorf("zip create %s: %w", dstName, err)
	}
	if _, err := io.Copy(w, src); err != nil {
		return fmt.Errorf("zip copy %s: %w", dstName, err)
	}
	return nil
}

func addBytesToZip(zw *zip.Writer, data []byte, dstName string, mode fs.FileMode) error {
	hdr := &zip.FileHeader{
		Name:   dstName,
		Method: zip.Deflate,
	}
	hdr.SetMode(mode)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return fmt.Errorf("zip create %s: %w", dstName, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("zip write %s: %w", dstName, err)
	}
	return nil
}

func quickstartText(version, ext string) string {
	prefix := "./"
	if ext != "" {
		prefix = `.\\`
	}
	return fmt.Sprintf(`blindcart %s

Quickstart:
1. Start the server (default 127.0.0.1:8080):
   %sserver%s

2. In another terminal, start the local client (default 127.0.0.1:8081):
   %sclient%s

3. Open http://127.0.0.1:8081 in your browser.

Flags & configuration:
- Run with --version to print the release version.
- Edit .env or override BLINDCART_SERVER_ADDR, BLINDCART_CLIENT_ADDR,
  BLINDCART_SERVER_URL, BLINDCART_KEYS_DIR, and BLINDCART_PROFILE.
`, version, prefix, ext, prefix, ext)
}
