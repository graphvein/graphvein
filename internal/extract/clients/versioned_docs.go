package clients

import (
	"fmt"
	"strings"
)

// This file holds the versioned documentation copies of T096 D
// (docs/extract/clients.md "Versioned documentation copies"): a client
// call in a Docusaurus versioned docs folder is matched against today's
// routes like any other call, and every link it gives carries the
// note-level assumption versioned_docs, because the copy documents an
// older server. Nothing is dropped and no confidence changes.

// VersionedDocsRows are the rows of the versioned documentation claim
// contract in table order; VD-U is the single default branch and comes
// last. Every branch that decides a row reports it through vdTag, so
// TestVDContract keeps the code, the table and the fixture 1:1.
var VersionedDocsRows = []string{"VD-1", "VD-L1", "VD-U"}

var vdTagHook func(row string)

// SetVersionedDocsTagHook installs (or, with nil, removes) the hook every
// versioned documentation branch reports its row to. Tests only; linking
// is single-threaded.
func SetVersionedDocsTagHook(hook func(row string)) { vdTagHook = hook }

func vdTag(row string) {
	if vdTagHook != nil {
		vdTagHook(row)
	}
}

// AssumeVersionedDocs is the assumption id of every link from a call in
// a versioned documentation copy (row VD-L1).
const AssumeVersionedDocs = "versioned_docs"

// versionedDocsLayout is the one layout of the closed list (row VD-1):
// Docusaurus's default docs plugin keeps version <name> under
// versioned_docs/version-<name>.
const versionedDocsLayout = "docusaurus"

// versionedDocsFolder reads row VD-1 from a call's repository-relative
// slash path: the first segment exactly "versioned_docs" followed
// directly by a directory segment "version-<name>" with a non-empty
// name. ok is false for every other path (row VD-U).
func versionedDocsFolder(file string) (folder, version string, ok bool) {
	segments := strings.Split(file, "/")
	// The last segment is the file itself, never the version directory.
	for i := 0; i+2 < len(segments); i++ {
		if segments[i] != "versioned_docs" {
			continue
		}
		name, found := strings.CutPrefix(segments[i+1], "version-")
		if !found || name == "" {
			continue
		}
		return strings.Join(segments[:i+2], "/"), name, true
	}
	return "", "", false
}

// versionedDocsAttributes marks a client call's stored attributes with
// the versioned documentation copy its file is in (row VD-1); a call in
// any other file is unchanged (row VD-U).
func versionedDocsAttributes(attrs map[string]any, file string) {
	folder, version, ok := versionedDocsFolder(file)
	if !ok {
		vdTag("VD-U")
		return
	}
	vdTag("VD-1")
	attrs["versioned_docs"] = map[string]any{"layout": versionedDocsLayout, "folder": folder, "version": version}
}

// VersionedDocsText is the shown text of the versioned_docs assumption of
// a call whose stored versioned_docs attribute names its copy (row
// VD-L1); "" when attrs names none.
func VersionedDocsText(attrs map[string]any) string {
	folder, version, ok := versionedDocsAttribute(attrs)
	if !ok {
		return ""
	}
	vdTag("VD-L1")
	return fmt.Sprintf("this call is in the documentation copy %s for version %s (Docusaurus versioned docs): it is matched against today's routes, which that version's server may not have had", folder, version)
}

func versionedDocsAttribute(attrs map[string]any) (folder, version string, ok bool) {
	switch d := attrs["versioned_docs"].(type) {
	case map[string]any:
		folder, _ = d["folder"].(string)
		version, _ = d["version"].(string)
	case map[string]string:
		folder, version = d["folder"], d["version"]
	}
	return folder, version, folder != "" && version != ""
}
