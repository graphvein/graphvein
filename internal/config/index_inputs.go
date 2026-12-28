package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file holds the index inputs of graphvein.yaml (ADR 0088, rows
// ST-41..ST-45 of docs/contract/claims/settings.md): the effective values
// of the keys an index run reads, in a canonical form, so a run can record
// what it was built with and freshness can say "settings changed since this
// index" naming the keys. The keys are the next_index_run rows of the
// Settings key table; at-once keys (ui.*, ide.editor, architecture.hide)
// are read on every request and never make an index stale.

// indexInputsFormat versions the canonical form. A record of another
// format is compared as unknown, never as unchanged or changed.
const indexInputsFormat = 1

// States of the settings an index was built with, compared with the
// current graphvein.yaml.
const (
	// IndexSettingsUnchanged: every index input has the value the run used.
	IndexSettingsUnchanged = "unchanged"
	// IndexSettingsChanged: at least one index input differs.
	IndexSettingsChanged = "changed"
	// IndexSettingsUnknown: the comparison proves nothing (the run did not
	// record its settings, or the current file does not load).
	IndexSettingsUnknown = "unknown"
)

// IndexInputs is the canonical form of the graphvein.yaml keys an index run
// reads: each key's effective value, the built-in default when the file
// does not set it. Lists are sorted without duplicates and maps are keyed
// objects, because the index reads patterns as a set (any match counts)
// and base paths as a Go map: order, duplicates, comments, quoting and
// layout change nothing the index produces, so they never change the
// inputs either.
type IndexInputs struct {
	values map[string]any
	// file is WithoutServicesHash of the text read, for the freshness of
	// graphvein.yaml itself (row ST-51); it is no index input.
	file string
}

// IndexInputKeys lists the index input keys in table order: the Settings
// keys that apply at the next index run.
func IndexInputKeys() []string {
	var keys []string
	for _, k := range settingKeys {
		if k.Applies == AppliesNextIndexRun {
			keys = append(keys, k.Key)
		}
	}
	return keys
}

// IndexInputsOf reads the index inputs of graphvein.yaml text (nil or
// empty: no file). The caller has validated data with Parse.
func IndexInputsOf(data []byte) (IndexInputs, error) {
	values, _, err := SettingValues(data)
	if err != nil {
		return IndexInputs{}, err
	}
	in := IndexInputs{values: map[string]any{}, file: WithoutServicesHash(data)}
	for _, v := range values {
		if v.Key.Applies != AppliesNextIndexRun {
			continue
		}
		in.values[v.Key.Key] = canonicalInput(v.Key, v.Value)
	}
	if len(data) > 0 {
		c, err := Parse(File, data)
		if err != nil {
			return IndexInputs{}, err
		}
		if wrappers := canonicalWrappers(c.Clients.Wrappers); len(wrappers) > 0 {
			in.values[WrappersInputKey] = wrappers
		}
		// The declarations of ADR 0108, recorded only when set (as
		// clients.wrappers).
		if prefixes := canonicalPrefixes(c.Routes.Prefixes); len(prefixes) > 0 {
			in.values[RoutePrefixesInputKey] = prefixes
		}
		if bases := canonicalEnvBases(c.Clients.EnvBases); len(bases) > 0 {
			in.values[EnvBasesInputKey] = bases
		}
		if external := canonicalList(c.Clients.ExternalBases); len(external) > 0 {
			in.values[ExternalBasesInputKey] = external
		}
		if examples := canonicalList(c.Clients.ExampleBases); len(examples) > 0 {
			in.values[ExampleBasesInputKey] = examples
		}
		if helpers := canonicalList(c.Clients.RequestHelpers); len(helpers) > 0 {
			in.values[RequestHelpersKey] = helpers
		}
		if services := canonicalServiceBases(c.Clients.ServiceBases); len(services) > 0 {
			in.values[ServiceBasesInputKey] = services
		}
		if folders := canonicalServiceFolders(c); len(folders) > 0 {
			in.values[ServiceFoldersKey] = folders
		}
		if include := canonicalList(c.DocsInclude); len(include) > 0 {
			in.values[DocsIncludeInputKey] = include
		}
		if exclude := canonicalList(c.DocsExclude); len(exclude) > 0 {
			in.values[DocsExcludeInputKey] = exclude
		}
		if folders := canonicalList(acceptedFolderNames(c.AcceptedFolders)); len(folders) > 0 {
			in.values[AcceptedFoldersKey] = folders
		}
	}
	return in, nil
}

// WrappersInputKey is the index input of the clients.wrappers declarations
// (ADR 0097). It is outside the Settings form (a list of mappings), and it
// is recorded only when the file declares a wrapper: a version that did
// not know the key refused a file that set it, so a record without it
// proves the run had no declaration, and the inputs of a repository
// without declarations stay what they were.
const WrappersInputKey = "clients.wrappers"

// canonicalWrappers is the order-free form of the valid declarations
// (lines left out: moving an entry changes nothing the index produces).
func canonicalWrappers(list []ClientWrapper) []ClientWrapper {
	out := append([]ClientWrapper(nil), list...)
	for i := range out {
		out[i].Line = 0
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Function < out[j].Function
	})
	return out
}

// canonicalInput is the order-free form of one effective value.
func canonicalInput(k SettingKey, value any) any {
	switch k.Kind {
	case SettingList:
		items, _ := value.([]string)
		out := append([]string{}, items...)
		sort.Strings(out)
		return slices.Compact(out)
	case SettingMap:
		pairs, _ := value.([]MapEntry)
		out := map[string]string{}
		for _, p := range pairs {
			out[p.Key] = p.Value
		}
		return out
	}
	return value
}

// LoadIndexInputs reads root's graphvein.yaml once and returns the
// configuration and its index inputs from the same bytes, so an index run
// records exactly the settings it used. A missing file gives the defaults.
func LoadIndexInputs(root string) (Config, IndexInputs, error) {
	path := filepath.Join(root, File)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		data, err = nil, nil
	}
	if err != nil {
		return Config{}, IndexInputs{}, fmt.Errorf("reading %s: %w", path, err)
	}
	c := Defaults()
	if data != nil {
		if c, err = Parse(path, data); err != nil {
			return Config{}, IndexInputs{}, err
		}
	}
	in, err := IndexInputsOf(data)
	if err != nil {
		return Config{}, IndexInputs{}, fmt.Errorf("reading the index settings of %s: %w", path, err)
	}
	return c, in, nil
}

// WithShapeDepth records the shape depth a run used when a flag (graphvein
// index --shape-depth) overrode the file's.
func (in IndexInputs) WithShapeDepth(depth int) IndexInputs {
	out := IndexInputs{values: map[string]any{}, file: in.file}
	for k, v := range in.values {
		out.values[k] = v
	}
	out.values["index.shape_depth"] = depth
	return out
}

// IsZero is true for inputs that were never read (an index run whose
// emitter did not report them).
func (in IndexInputs) IsZero() bool { return in.values == nil }

// Hash is "sha256:" and the hex digest of the canonical JSON of the values.
func (in IndexInputs) Hash() string {
	data, _ := json.Marshal(in.values)
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// indexInputsRecord is the document an index run stores.
type indexInputsRecord struct {
	Format int                        `json:"format"`
	Hash   string                     `json:"hash"`
	Values map[string]json.RawMessage `json:"values"`
	File   string                     `json:"file_without_services,omitempty"`
}

// recordedValue is a setting's value as an index run records it: a
// credential in a URL is not stored (ADR 0122). A change of nothing but the
// credential still changes the hash.
func recordedValue(v any) json.RawMessage {
	data, _ := json.Marshal(v)
	return json.RawMessage(secretclass.MaskURLText(string(data)))
}

// Record is the document an index run stores with its run: the format,
// the hash and every key's canonical value. Empty for zero inputs.
func (in IndexInputs) Record() string {
	if in.IsZero() {
		return ""
	}
	values := map[string]json.RawMessage{}
	for k, v := range in.values {
		values[k] = recordedValue(v)
	}
	data, _ := json.Marshal(indexInputsRecord{Format: indexInputsFormat, Hash: in.Hash(), Values: values, File: in.file})
	return string(data)
}

// OnlyServicesChanged reports that root's graphvein.yaml differs from the
// file the run of record read in nothing but its services section: what an
// index depends on there is compared as a setting (rows ST-51, ST-52). False without proof: no record of
// it, or a file that does not parse.
func OnlyServicesChanged(record, root string) bool {
	var r indexInputsRecord
	if record == "" || json.Unmarshal([]byte(record), &r) != nil || r.Format != indexInputsFormat || r.File == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, File))
	if os.IsNotExist(err) {
		data, err = nil, nil
	}
	return err == nil && WithoutServicesHash(data) == r.File
}

// IndexSettings compares the settings an index run recorded with the
// current ones. Every field but State may be empty.
type IndexSettings struct {
	State string
	// ChangedKeys are the index input keys whose value differs, in table
	// order.
	ChangedKeys []string
	// UnknownKeys are current index input keys the record does not hold
	// (a key added after the run): their value at the run is not known.
	UnknownKeys []string
	// IndexHash is the recorded hash; CurrentHash the current one.
	IndexHash, CurrentHash string
	// Reason says why the state is unknown.
	Reason string
}

// CompareIndexInputs compares a run's record (empty: not recorded) with
// the current inputs. It never reports unchanged without proof: a missing
// or unreadable record, another format, or a key the record lacks makes
// the answer unknown unless another key has provably changed.
func CompareIndexInputs(record string, current IndexInputs) IndexSettings {
	out := IndexSettings{State: IndexSettingsUnknown}
	if !current.IsZero() {
		out.CurrentHash = current.Hash()
	}
	if record == "" {
		out.Reason = "the index run did not record its settings (an index from before settings were recorded, or from an external indexer)"
		return out
	}
	var r indexInputsRecord
	if err := json.Unmarshal([]byte(record), &r); err != nil {
		out.Reason = "the recorded settings do not decode: " + err.Error()
		return out
	}
	if r.Format != indexInputsFormat {
		out.Reason = fmt.Sprintf("the settings were recorded in format %d; this version reads format %d", r.Format, indexInputsFormat)
		return out
	}
	out.IndexHash = r.Hash
	if current.IsZero() {
		out.Reason = "the current settings are not known"
		return out
	}
	for _, key := range IndexInputKeys() {
		stored, ok := r.Values[key]
		if !ok {
			out.UnknownKeys = append(out.UnknownKeys, key)
			continue
		}
		now := recordedValue(current.values[key])
		var compact bytes.Buffer
		if err := json.Compact(&compact, stored); err != nil || !bytes.Equal(compact.Bytes(), now) {
			out.ChangedKeys = append(out.ChangedKeys, key)
		}
	}
	// The declarations outside the form (clients.wrappers, ADR 0097;
	// routes.prefixes, clients.env_bases, clients.external_bases, ADR
	// 0108): absent on both sides is no declaration on both.
	for _, key := range declarationKeys {
		stored, recorded := r.Values[key]
		now, declared := current.values[key]
		if recorded || declared {
			data := recordedValue(now)
			var compact bytes.Buffer
			if !recorded || !declared || json.Compact(&compact, stored) != nil || !bytes.Equal(compact.Bytes(), data) {
				out.ChangedKeys = append(out.ChangedKeys, key)
			}
		}
	}
	switch {
	case len(out.ChangedKeys) > 0:
		out.State = IndexSettingsChanged
	case len(out.UnknownKeys) > 0:
		out.Reason = "the index run did not record these keys"
	default:
		out.State = IndexSettingsUnchanged
	}
	return out
}

// IndexSettingsAt compares a run's record with root's graphvein.yaml as it
// is now. A file that does not load (or cannot be read) is unknown with
// the decoder's message.
func IndexSettingsAt(record, root string) IndexSettings {
	path := filepath.Join(root, File)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		data, err = nil, nil
	}
	if err == nil && data != nil {
		// The file's own name, not its absolute path, so an answer
		// never carries the checkout's location.
		_, err = Parse(File, data)
	}
	var current IndexInputs
	if err == nil {
		current, err = IndexInputsOf(data)
	}
	if err != nil {
		return UnknownIndexSettings(record, "the current "+File+" does not load: "+err.Error())
	}
	return CompareIndexInputs(record, current)
}

// UnknownIndexSettings is the comparison when the current settings are not
// known (the file does not load, or it is not here), with the record's
// hash when it has one.
func UnknownIndexSettings(record, reason string) IndexSettings {
	out := CompareIndexInputs(record, IndexInputs{})
	out.State, out.ChangedKeys, out.UnknownKeys, out.Reason = IndexSettingsUnknown, nil, nil, reason
	return out
}

// WrappersChanged reports whether two graphvein.yaml texts, both of which
// load, differ in an index-input declaration outside the Settings form
// (clients.wrappers, ADR 0097; routes.prefixes and clients.env_bases, ADR
// 0108): an edit that changes one needs a re-index although it changes no
// form key.
func WrappersChanged(before, after []byte) bool {
	return len(DeclarationsChanged(before, after)) > 0
}

// DeclarationsChanged names the index-input declarations outside the
// Settings form (clients.wrappers, routes.prefixes, clients.env_bases)
// whose canonical value differs between two texts; every one when either
// does not load.
func DeclarationsChanged(before, after []byte) []string {
	keys := declarationKeys
	a, errA := IndexInputsOf(before)
	b, errB := IndexInputsOf(after)
	if errA != nil || errB != nil {
		return keys
	}
	var out []string
	for _, k := range keys {
		x, _ := json.Marshal(a.values[k])
		y, _ := json.Marshal(b.values[k])
		if !bytes.Equal(x, y) {
			out = append(out, k)
		}
	}
	return out
}
