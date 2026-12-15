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
// while their trees are alive. The parser only reads them; nothing is
// run. A file that fails to parse is read as unread, so the package's
// generated configuration stays unread too (row SK-U). The readings are
// kept in the shared re-index cache (pass sveltekit-config), keyed on the
// files' paths and content hashes, so an unchanged repository parses
// nothing again.
func readSvelteKit(ctx context.Context, files []scan.File, dropped map[string]contract.Diagnostic, options parse.Options, pipeline func(context.Context, []parse.Job, parse.Options, func(int, parse.Result)) error, cache *entryCache) (map[string]typescript.SvelteKitFile, error) {
	sources := map[string][]byte{}
	hashes := map[string]string{}
	for _, f := range files {
		if _, bad := dropped[f.Record.Path]; !bad {
			sources[f.Record.Path] = f.Source
			hashes[f.Record.Path] = f.Record.ContentHash
		}
	}
	targets := typescript.SvelteKitConfigFiles(sources)
	if len(targets) == 0 {
		return map[string]typescript.SvelteKitFile{}, nil
	}
	h := sha256.New()
	h.Write([]byte(svelteKitCacheFormat + "\n"))
	for _, file := range targets {
		fmt.Fprintf(h, "%s\x00%s\n", file, hashes[file])
	}
	key := hex.EncodeToString(h.Sum(nil))
	if data, ok := cache.Load(svelteKitCachePass, key); ok {
		var cached map[string]typescript.SvelteKitFile
		if json.Unmarshal(data, &cached) == nil && len(cached) == len(targets) {
			cache.Save(svelteKitCachePass, key, data)
			return cached, nil
		}
	}
	jobs := make([]parse.Job, len(targets))
	for i, file := range targets {
		jobs[i] = parse.Job{Language: typescript.SvelteKitLanguage(file), Source: sources[file]}
	}
	out := make(map[string]typescript.SvelteKitFile, len(targets))
	err := pipeline(ctx, jobs, options, func(i int, result parse.Result) {
		out[targets[i]] = typescript.ReadSvelteKitFile(targets[i], result.Root, result.SyntaxError, result.Err)
	})
	if err != nil {
		return nil, fmt.Errorf("parsing SvelteKit configuration files: %w", err)
	}
	if data, err := json.Marshal(out); err == nil {
		cache.Save(svelteKitCachePass, key, data)
	}
	return out, nil
}

// svelteKitCachePass names the SvelteKit readings in the shared re-index
// cache; svelteKitCacheFormat changes when the reading changes.
const (
	svelteKitCachePass   = "sveltekit-config"
	svelteKitCacheFormat = "sveltekit-config-1"
)
