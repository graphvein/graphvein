// Command npm makes the npm packages of a release from its archives: one
// package per system, which holds the archive's program and notices unchanged,
// and the package graphvein, a launcher that depends on them (ADR 0129).
//
//	go run ./scripts/npm -version v0.1.0 -archives dist -out npm-packages
//
// The archives folder must hold SHA256SUMS; an archive that does not match it
// stops the command. The packages are written as .tgz files, reproducible
// like the archives, and their names are printed in the order they must be
// published: graphvein last, so that it never names a package that is not
// there yet. -targets makes the packages of some systems only, for a test.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

//go:embed graphvein.js
var launcher []byte

//go:embed README.md
var readme []byte

const (
	repository = "git+https://github.com/graphvein/graphvein.git"
	homepage   = "https://graphvein.com/"
	about      = "Trace any route, call or table across your stack"
)

// system is one release target and how npm names it.
type system struct{ goos, goarch, os, cpu, title string }

var systems = []system{
	{"darwin", "amd64", "darwin", "x64", "macOS on Intel processors"},
	{"darwin", "arm64", "darwin", "arm64", "macOS on Apple silicon"},
	{"linux", "amd64", "linux", "x64", "Linux on x64 processors"},
	{"linux", "arm64", "linux", "arm64", "Linux on arm64 processors"},
	{"windows", "amd64", "win32", "x64", "Windows on x64 processors"},
	{"windows", "arm64", "win32", "arm64", "Windows on arm64 processors"},
}

func (s system) target() string { return s.goos + "/" + s.goarch }
func (s system) name() string   { return "@graphvein/" + s.os + "-" + s.cpu }

func (s system) program() string {
	if s.goos == "windows" {
		return "graphvein.exe"
	}
	return "graphvein"
}

// versionRe is the release workflow's form of a version.
var versionRe = regexp.MustCompile(`^v([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.]+)?)$`)

func main() {
	version := flag.String("version", "", "release version, for example v0.1.0")
	archives := flag.String("archives", "", "folder with the release archives and SHA256SUMS")
	out := flag.String("out", "", "folder that receives the packages")
	targets := flag.String("targets", "", "GOOS/GOARCH pairs separated by spaces (default: all)")
	flag.Parse()
	names, err := Make(*version, *archives, *out, strings.Fields(*targets))
	if err != nil {
		slog.Error("npm packages", "err", err)
		os.Exit(1)
	}
	for _, n := range names {
		fmt.Println(n)
	}
}

// file is one file of a package.
type file struct {
	name string
	data []byte
	mode int64
}

// Make writes the packages into out and returns their file names in
// publishing order.
func Make(version, archives, out string, targets []string) ([]string, error) {
	m := versionRe.FindStringSubmatch(version)
	if m == nil {
		return nil, fmt.Errorf("version %q is not vMAJOR.MINOR.PATCH[-PRERELEASE]", version)
	}
	if archives == "" || out == "" {
		return nil, errors.New("-archives and -out are needed")
	}
	sums, err := readSums(filepath.Join(archives, "SHA256SUMS"))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, fmt.Errorf("creating %s: %w", out, err)
	}
	var names []string
	var legal []file // LICENSE and NOTICE, the same in every archive
	var when time.Time
	optional := map[string]string{}
	for _, s := range systems {
		optional[s.name()] = m[1]
		if len(targets) > 0 && !slices.Contains(targets, s.target()) {
			continue
		}
		files, date, err := readArchive(archives, version, s, sums)
		if err != nil {
			return nil, err
		}
		when, legal = date, legal[:0]
		for _, f := range files {
			if f.name == "LICENSE" || f.name == "NOTICE" {
				legal = append(legal, f)
			}
		}
		manifest, err := encode(map[string]any{
			"name": s.name(), "version": m[1],
			"description": "The Graphvein program for " + s.title + ". Install the package graphvein instead.",
			"license":     "Apache-2.0", "homepage": homepage,
			"repository": map[string]string{"type": "git", "url": repository},
			"os":         []string{s.os}, "cpu": []string{s.cpu},
			"engines": map[string]string{"node": ">=18"},
			// Yarn would otherwise keep the program inside a zip file.
			"preferUnplugged": true,
			"publishConfig":   map[string]string{"access": "public"},
		})
		if err != nil {
			return nil, err
		}
		// The archive's README is about the archives.
		files = slices.DeleteFunc(files, func(f file) bool { return f.name == "README.md" })
		note := fmt.Sprintf("# %s\n\nThe Graphvein program for %s. It is installed with the package\n[graphvein](https://www.npmjs.com/package/graphvein): `npm install -g graphvein`.\n", s.name(), s.title)
		name, err := pack(out, s.name(), m[1], when, append([]file{{"package.json", manifest, 0o644}, {"README.md", []byte(note), 0o644}}, files...))
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	if len(names) == 0 || len(targets) > 0 && len(names) != len(targets) {
		return nil, fmt.Errorf("targets %v are not all release targets", targets)
	}
	manifest, err := encode(map[string]any{
		"name": "graphvein", "version": m[1], "description": about,
		"license": "Apache-2.0", "homepage": homepage,
		"repository":           map[string]string{"type": "git", "url": repository},
		"bugs":                 "https://github.com/graphvein/graphvein/issues",
		"keywords":             []string{"code-graph", "architecture", "static-analysis", "api", "call-graph", "mcp", "cli"},
		"bin":                  map[string]string{"graphvein": "bin/graphvein.js"},
		"engines":              map[string]string{"node": ">=18"},
		"optionalDependencies": optional,
		"publishConfig":        map[string]string{"access": "public"},
	})
	if err != nil {
		return nil, err
	}
	name, err := pack(out, "graphvein", m[1], when, append([]file{
		{"package.json", manifest, 0o644},
		{"bin/graphvein.js", normalize(launcher), 0o755},
		{"README.md", normalize(readme), 0o644},
	}, legal...))
	if err != nil {
		return nil, err
	}
	return append(names, name), nil
}

// normalize undoes the line ends of a Windows checkout.
func normalize(text []byte) []byte { return bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n")) }

func encode(manifest map[string]any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(manifest); err != nil {
		return nil, fmt.Errorf("writing package.json: %w", err)
	}
	return b.Bytes(), nil
}

func readSums(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading the checksums: %w", err)
	}
	sums := map[string]string{}
	for _, line := range strings.Split(string(normalize(data)), "\n") {
		if sum, name, ok := strings.Cut(line, "  "); ok {
			sums[name] = sum
		}
	}
	return sums, nil
}

// readArchive returns the files of one release archive, checked against its
// checksum, and the date they carry.
func readArchive(dir, version string, s system, sums map[string]string) ([]file, time.Time, error) {
	base := fmt.Sprintf("graphvein-%s-%s-%s", version, s.goos, s.goarch)
	name := base + ".tar.gz"
	if s.goos == "windows" {
		name = base + ".zip"
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("reading the archive: %w", err)
	}
	if sum := sha256.Sum256(data); sums[name] != hex.EncodeToString(sum[:]) {
		return nil, time.Time{}, fmt.Errorf("%s does not match SHA256SUMS", name)
	}
	read := readTarGz
	if s.goos == "windows" {
		read = readZip
	}
	files, when, err := read(data, base+"/")
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("reading %s: %w", name, err)
	}
	for _, want := range []string{s.program(), "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES"} {
		if !slices.ContainsFunc(files, func(f file) bool { return f.name == want }) {
			return nil, time.Time{}, fmt.Errorf("%s holds no %s", name, want)
		}
	}
	return files, when, nil
}

func add(files []file, prefix, name string, r io.Reader) ([]file, error) {
	short, ok := strings.CutPrefix(name, prefix)
	if !ok || short == "package.json" || strings.Contains(short, "/") {
		return nil, fmt.Errorf("unexpected entry %s", name)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	f := file{short, data, 0o644}
	if short == "graphvein" || short == "graphvein.exe" {
		f.mode = 0o755
	}
	return append(files, f), nil
}

func readTarGz(data []byte, prefix string) (files []file, when time.Time, err error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, when, err
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, when, nil
		}
		if err != nil {
			return nil, when, err
		}
		when = h.ModTime
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if files, err = add(files, prefix, h.Name, tr); err != nil {
			return nil, when, err
		}
	}
}

func readZip(data []byte, prefix string) (files []file, when time.Time, err error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, when, err
	}
	for _, f := range zr.File {
		when = f.Modified
		if f.FileInfo().IsDir() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, when, err
		}
		files, err = add(files, prefix, f.Name, r)
		r.Close()
		if err != nil {
			return nil, when, err
		}
	}
	return files, when, nil
}

// pack writes a package as npm pack names it: @graphvein/linux-x64 becomes
// graphvein-linux-x64-VERSION.tgz.
func pack(out, name, version string, when time.Time, files []file) (string, error) {
	var b bytes.Buffer
	gz, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	tw := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Typeflag: tar.TypeReg, Name: "package/" + f.name, Mode: f.mode, Size: int64(len(f.data)), ModTime: when.UTC(), Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(h); err != nil {
			return "", fmt.Errorf("packing %s: %w", name, err)
		}
		if _, err := tw.Write(f.data); err != nil {
			return "", fmt.Errorf("packing %s: %w", name, err)
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		return "", fmt.Errorf("packing %s: %w", name, err)
	}
	file := strings.NewReplacer("@", "", "/", "-").Replace(name) + "-" + version + ".tgz"
	if err := os.WriteFile(filepath.Join(out, file), b.Bytes(), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", file, err)
	}
	return file, nil
}
