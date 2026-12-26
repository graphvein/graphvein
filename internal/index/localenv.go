package index

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/routeservice"
)

// maxLocalEnv bounds a local env file the identity pass reads.
const maxLocalEnv = 1 << 20

// localEnvReader reads, for the identity pass (row CE-19 of
// docs/extract/service-identity.md), an env file the scan did not retain:
// a regular file under root (not a symlink), at most 1 MiB of valid UTF-8,
// with line ends normalized. Its content is used only to resolve hosts
// and is never stored.
func localEnvReader(root string, sources map[string][]byte) func(string) ([]byte, bool) {
	return func(p string) ([]byte, bool) {
		if _, retained := sources[p]; retained {
			return nil, false
		}
		full := filepath.Join(root, filepath.FromSlash(p))
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxLocalEnv {
			return nil, false
		}
		raw, err := os.ReadFile(full)
		if err != nil || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return nil, false
		}
		return bytes.ReplaceAll(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n")), true
	}
}

// OutboundDeclarations are graphvein.yaml's answers for server-side calls
// (ADR 0108): read at link time by the outbound passes, and by a preview
// of what they would link. files are the indexed files: a folder without one
// is no service's (row RS-15).
func OutboundDeclarations(cfg config.Config, identityNodes []contract.Node, files []string) outbound.Declarations {
	services := map[string]string{}
	for _, b := range cfg.Clients.ServiceBases {
		services[b.Base] = b.Service
	}
	var values []outbound.DeclaredValue
	for _, b := range cfg.Clients.EnvBases {
		values = append(values, outbound.DeclaredValue{Expression: b.Expression, Environment: b.Use, Value: b.UsedValue()})
	}
	return outbound.NewDeclarations(cfg.Clients.ExternalBases, cfg.Clients.ExampleBases, cfg.Clients.RequestHelpers).WithServices(services).WithValues(values).WithTests(cfg.Tests).
		WithNamed(routeservice.Named(identityNodes, slices.DeleteFunc(config.LinkingServiceFolders(cfg), func(s config.ServiceFolder) bool {
			return !routeservice.HasFiles(s.Folder, files)
		})))
}

// indexedSource returns a file's text from the working tree when it is the
// text this run read (its content hash equals the digest's); the Python
// outbound pass reads a declared helper's call-site lines from it.
func indexedSource(root string, digests map[string]entry.FileDigest) func(string) ([]byte, bool) {
	return func(p string) ([]byte, bool) {
		d, ok := digests[p]
		if !ok {
			return nil, false
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || contract.ContentHash(raw) != d.Hash {
			return nil, false
		}
		return raw, true
	}
}
