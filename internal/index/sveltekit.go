package index

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/scan"
)

// readSvelteKit parses the svelte.config and Vite config files of the
// SvelteKit packages (typescript.SvelteKitConfigFiles) and reads them
// while their trees are alive (readConfigs). A file that fails to parse is
// read as unread, so the package's generated configuration stays unread
// too (row SK-U).
func readSvelteKit(ctx context.Context, files []scan.File, dropped map[string]contract.Diagnostic, options parse.Options, pipeline configPipeline, cache *entryCache) (map[string]typescript.SvelteKitFile, error) {
	return readConfigs(ctx, files, dropped, options, pipeline, cache, svelteKitCachePass, svelteKitCacheFormat, typescript.SvelteKitConfigFiles, typescript.ReadSvelteKitFile)
}

// readBuildConfigs reads the tsdown.config and tsup.config files beside a
// package.json (typescript.BuildConfigFiles) the same way.
func readBuildConfigs(ctx context.Context, files []scan.File, dropped map[string]contract.Diagnostic, options parse.Options, pipeline configPipeline, cache *entryCache) (map[string]typescript.BuildConfigFile, error) {
	return readConfigs(ctx, files, dropped, options, pipeline, cache, buildConfigCachePass, buildConfigCacheFormat, typescript.BuildConfigFiles, typescript.ReadBuildConfig)
}

type configPipeline = func(context.Context, []parse.Job, parse.Options, func(int, parse.Result)) error

// readConfigs parses the configuration files list names and reads each
// with read while its tree is alive. The parser only reads them; nothing
// is run. The readings are kept in the shared re-index cache under pass,
// keyed on the format, the files' paths and content hashes, so an
// unchanged repository parses nothing again.
func readConfigs[T any](ctx context.Context, files []scan.File, dropped map[string]contract.Diagnostic, options parse.Options, pipeline configPipeline, cache *entryCache, pass, format string, list func(map[string][]byte) []string, read func(string, *parse.Node, bool, error) T) (map[string]T, error) {
	sources := map[string][]byte{}
	hashes := map[string]string{}
	for _, f := range files {
		if _, bad := dropped[f.Record.Path]; !bad {
			sources[f.Record.Path] = f.Source
			hashes[f.Record.Path] = f.Record.ContentHash
		}
	}
	targets := list(sources)
	if len(targets) == 0 {
		return map[string]T{}, nil
	}
	h := sha256.New()
	h.Write([]byte(format + "\n"))
	for _, file := range targets {
		fmt.Fprintf(h, "%s\x00%s\n", file, hashes[file])
	}
	key := hex.EncodeToString(h.Sum(nil))
	if data, ok := cache.Load(pass, key); ok {
		var cached map[string]T
		if json.Unmarshal(data, &cached) == nil && len(cached) == len(targets) {
			cache.Save(pass, key, data)
			return cached, nil
		}
	}
	jobs := make([]parse.Job, len(targets))
	for i, file := range targets {
		jobs[i] = parse.Job{Language: typescript.SvelteKitLanguage(file), Source: sources[file]}
	}
	out := make(map[string]T, len(targets))
	err := pipeline(ctx, jobs, options, func(i int, result parse.Result) {
		out[targets[i]] = read(targets[i], result.Root, result.SyntaxError, result.Err)
	})
	if err != nil {
		return nil, fmt.Errorf("parsing configuration files (%s): %w", pass, err)
	}
	if data, err := json.Marshal(out); err == nil {
		cache.Save(pass, key, data)
	}
	return out, nil
}

// buildConfigCachePass and buildConfigCacheFormat are the same for the
// bundler configurations.
const (
	buildConfigCachePass   = "build-config"
	buildConfigCacheFormat = "build-config-1"
)

// svelteKitCachePass names the SvelteKit readings in the shared re-index
// cache; svelteKitCacheFormat changes when the reading changes.
const (
	svelteKitCachePass   = "sveltekit-config"
	svelteKitCacheFormat = "sveltekit-config-1"
)
