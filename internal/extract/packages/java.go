package packages

import (
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/javabuild"
)

// JavaBuildAttribute is the package attribute holding what a Maven or
// Gradle build file writes beyond names (ADR 0117): the versions the
// repository writes, the modules and the proven Spring majors.
const JavaBuildAttribute = "java_build"

// readJavaBuild is rows CM-M6 (pom.xml) and CM-M7 (build.gradle,
// build.gradle.kts), and CM-W1 for a build file that only groups modules.
func readJavaBuild(b *javabuild.Module) (*manifest, string) {
	if b.Malformed {
		return nil, "not well-formed XML with a project root"
	}
	row := "CM-M6"
	if b.Ecosystem == "gradle" {
		row = "CM-M7"
	}
	// A Maven aggregator (packaging pom with modules) builds no artifact; a
	// Gradle root script of a build with subprojects that declares no
	// dependency of its own configures them only.
	if b.Aggregator || b.Ecosystem == "gradle" && len(b.Modules) > 0 && len(b.Names()) == 0 {
		tag("CM-W1/" + b.Ecosystem)
		return nil, ""
	}
	tag(row)
	declared := make([]any, 0, len(b.Dependencies))
	for _, d := range b.Dependencies {
		if !d.Own {
			continue
		}
		var version any
		if d.Version != "" {
			version = d.Version
		}
		entry := map[string]any{"name": d.Name(), "version": version, "version_from": d.From, "scope": d.Scope}
		if d.Written != "" {
			// The version as written, which names no one version.
			entry["version_written"] = d.Written
		}
		declared = append(declared, entry)
	}
	unread := 0
	for _, u := range b.Unread {
		unread += u.N
	}
	build := map[string]any{"declared": declared, "declarations_not_read": unread, "parent": nil, "spring_boot_major": nil, "spring_framework_major": nil}
	if b.Parent != "" {
		build["parent"] = b.Parent
	}
	if b.BootMajor != 0 {
		build["spring_boot_major"], build["spring_boot_from"] = b.BootMajor, b.BootFrom
	}
	if b.FrameworkMajor != 0 {
		build["spring_framework_major"], build["spring_framework_from"] = b.FrameworkMajor, b.FrameworkFrom
	}
	if len(b.Modules) > 0 {
		build["modules"] = asWritten(b.Modules)
	}
	return &manifest{file: b.File, ecosystem: b.Ecosystem, name: b.Name, attrs: map[string]any{"dependencies": sortedSet(b.Names()), JavaBuildAttribute: build}}, ""
}

// jvmMain is a program entry in a source file under src/main: Java's main
// method or a Kotlin top-level main.
// A comment line never starts with one of them.
var jvmMain = regexp.MustCompile(`(?m)^[ \t]*(?:void[ \t]+main[ \t]*\(|public[ \t]+static[ \t]+void[ \t]+main[ \t]*\(|static[ \t]+public[ \t]+void[ \t]+main[ \t]*\(|(?:suspend[ \t]+)?fun[ \t]+main[ \t]*\()`)

// androidApp is the Gradle plugin that builds an Android app, written as its
// id or as its alias in a version catalog. A module that only names it for its
// subprojects ("apply false") builds none.
var androidApp = regexp.MustCompile(`(?m)(?:^|\{)[ \t]*(?:id|alias|apply)\b[^\n/]*(?:com\.android\.application|plugins\.android\.?[aA]pplication)['")]*[ \t)]*(?:version[ \t]*\(?["'][^"'\n]*["']\)?)?[ \t]*\}?[ \t]*$`)

// jvmMainFiles are the files under the module's src/main that hold a program
// entry (the counterpart of the Go main_files); a module without one is a
// library. files is sorted.
func jvmMainFiles(sources map[string][]byte, files []string, dir string) []any {
	prefix := "src/main/"
	if dir != "." {
		prefix = dir + "/" + prefix
	}
	var out []string
	for _, f := range files {
		if !strings.HasPrefix(f, prefix) {
			continue
		}
		if ext := path.Ext(f); (ext == ".java" || ext == ".kt") && jvmMain.Match(sources[f]) {
			out = append(out, f)
		}
	}
	return sortedSet(out)
}
