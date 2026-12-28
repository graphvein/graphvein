// Package generated recognises files a program wrote: committed bundler
// output (ADR 0085), minified code, lock files, source maps and files that
// say so themselves. The scanner, the client linker and the text search share
// it, so it imports none of them.
package generated

import (
	"bytes"
	"path"
	"regexp"
)

// BundleMarker is one row of the closed list of committed bundler output
// markers (ADR 0085, docs/extract/clients.md "Committed bundler output"):
// a file whose repository path matches Path and whose content is minified
// is a bundler's build output. Such a file is still indexed, but its
// client calls are not linked to routes: a bundle repeats requests its
// sources already make, and minified code defeats the rules that keep
// links precise (T034: 11 of owncast's 12 false links came from it).
type BundleMarker struct {
	ID, Bundler, Layout string
	Path                *regexp.Regexp
	// Hash, when set, must also match: the hash part is not a word.
	Hash *regexp.Regexp
}

// BundleMarkers is the closed list; a file no row matches keeps every
// client rule (row GB-U).
var BundleMarkers = []BundleMarker{
	{ID: "GB-1", Bundler: "Next.js", Layout: "_next/static/", Path: regexp.MustCompile(`(^|/)_next/static/.+\.m?js$`)},
	// Vite's default hash is 8 characters of [A-Za-z0-9_-]; one with no
	// digit and no capital letter reads as a word (user-settings.js), so it
	// is no hash here (a real Vite hash is lower case only about once in a
	// thousand names).
	{ID: "GB-2", Bundler: "Vite", Layout: "assets/<name>-<hash>.js", Path: regexp.MustCompile(`(^|/)assets/[^/]+-[A-Za-z0-9_-]{8}\.m?js$`), Hash: regexp.MustCompile(`-[A-Za-z0-9_-]*[0-9A-Z][A-Za-z0-9_-]*\.m?js$`)},
	// Create React App names chunks [name].[contenthash:8].chunk.js.
	{ID: "GB-3", Bundler: "webpack (Create React App)", Layout: "static/js/<name>.<hash>[.chunk].js", Path: regexp.MustCompile(`(^|/)static/js/[^/]+\.[0-9a-f]{8}(\.chunk)?\.js$`)},
}

// MinifiedLine is the length (bytes) from which a line can count as
// minified (see minified).
const MinifiedLine = 1000

// Marker returns the marker of a committed bundler output file, or
// nil when the path matches no marker or the file is not minified (a
// non-minified file in a build directory keeps every rule).
func Marker(file string, source []byte) *BundleMarker {
	for i := range BundleMarkers {
		m := &BundleMarkers[i]
		if m.Path.MatchString(file) && (m.Hash == nil || m.Hash.MatchString(file)) && minified(source) {
			return m
		}
	}
	return nil
}

// BuiltBundle reports committed bundler output (a file a row of
// BundleMarkers names): its requests are its sources' requests again.
func BuiltBundle(file string, source []byte) bool { return Marker(file, source) != nil }

// BundlePath reports a path a row of BundleMarkers names; whether the file
// is minified too, only its source tells.
func BundlePath(file string) bool {
	for i := range BundleMarkers {
		m := &BundleMarkers[i]
		if m.Path.MatchString(file) && (m.Hash == nil || m.Hash.MatchString(file)) {
			return true
		}
	}
	return false
}

// minified decides for the whole file: it is minified when its dense
// long lines hold at least half of its bytes. A dense long line has at
// least MinifiedLine bytes and at least one ';' or '}' per 100 bytes, as
// minified code has (owncast's chunks with client calls: 96% or more of
// their bytes); a long data: URI, a base64 string or other long text in a
// hand-written file is not dense, and one long line in a longer file does
// not hold half of it.
func minified(source []byte) bool {
	dense := 0
	rest := source
	for len(rest) > 0 {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i], rest[i+1:]
		} else {
			rest = nil
		}
		if len(line) >= MinifiedLine && (bytes.Count(line, []byte(";"))+bytes.Count(line, []byte("}")))*100 >= len(line) {
			dense += len(line) + 1
		}
	}
	return len(source) > 0 && dense*2 >= len(source)
}

// lockFiles are the files a package manager writes.
var lockFiles = map[string]bool{"package-lock.json": true, "npm-shrinkwrap.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "bun.lock": true, "deno.lock": true, "uv.lock": true,
	"poetry.lock": true, "Pipfile.lock": true, "pdm.lock": true, "Cargo.lock": true, "go.sum": true, "composer.lock": true, "Gemfile.lock": true, "pubspec.lock": true, "packages.lock.json": true, "gradle.lockfile": true}

// generatedName finds minified code and source maps by their name.
var generatedName = regexp.MustCompile(`\.(?:min\.(?:js|mjs|css)|(?:js|mjs|css)\.map)$`)

// generatedNote finds the note a generator writes at the top of a file: Go's
// convention, and the @generated mark many other generators write.
var generatedNote = regexp.MustCompile(`(?m)^\W*Code generated .* DO NOT EDIT\.?\W*$|^\W*@generated\b`)

// Name reports a file whose name alone says a program wrote it: a lock file,
// minified code or a source map.
func Name(file string) bool {
	return lockFiles[path.Base(file)] || generatedName.MatchString(file)
}

// Text reports a file a program wrote: one Name reports, a bundle (ADR 0085)
// or a file whose first lines say so.
func Text(file string, data []byte) bool {
	return Name(file) || BuiltBundle(file, data) || generatedNote.Match(data[:min(len(data), 1024)])
}

// script finds the files a JavaScript build writes.
var script = regexp.MustCompile(`\.(?:js|mjs|cjs)$`)

// compiled finds what a TypeScript compiler or webpack writes at the top of
// a file.
var compiled = regexp.MustCompile(`(?m)^Object\.defineProperty\(exports, "__esModule"|^/\*{6}/ \(`)

// sourceMap finds the comment that names a file's source map.
var sourceMap = regexp.MustCompile(`^(?://|/\*)[#@] sourceMappingURL=`)

// Output reports a file Text reports, and a script with the marks of build
// output: minified text, the first lines a compiler writes, or a source map
// comment as its last line. It decides whether a folder named build holds
// source (row CR-49 of docs/contract/claims/couldnt-read.md), where a file
// wrongly taken for source would double the calls and routes it was made of.
func Output(file string, data []byte) bool {
	if Text(file, data) {
		return true
	}
	if !script.MatchString(file) {
		return false
	}
	end := bytes.TrimSpace(data)
	last := end[bytes.LastIndexByte(end, '\n')+1:]
	return minified(data) || compiled.Match(data[:min(len(data), 1024)]) || sourceMap.Match(last)
}
