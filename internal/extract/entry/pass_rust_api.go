package entry

import (
	_ "embed"
	"strings"
)

// The Rust API audit's rows the pass reads by name (section "API audit" of
// docs/contract/claims/entry-rust.md): clap_builder's `Command` and
// `ArgMatches` methods, the derive traits' methods and the exported macros,
// clap_derive's magic keys, helpers and derives, rmcp-macros' attribute
// macros and keys, and rmcp's `ToolRouter` methods. A `#[command(key = ..)]`
// that is no magic key is the `Command` method of that name (clap_derive
// `item.rs` `push_method_`), so the method rows classify the derive keys
// too; a key or method the table does not list is refused (Q-RA2-5: a user
// trait in scope could give it a meaning).
//
//go:embed pass_rust_api.txt
var rsAPIData string

// RsAPIRow is one row of the table: id (RA-n), library, kind, name, class
// (read, refuse, no-effect), claim rows and releases.
type RsAPIRow struct {
	ID, Library, Kind, Name, Class, Rows, Releases string
}

var rsAPIRows, rsAPIByName = rsParseAPI(rsAPIData)

func rsParseAPI(data string) ([]RsAPIRow, map[string]RsAPIRow) {
	var rows []RsAPIRow
	by := map[string]RsAPIRow{}
	for _, line := range strings.Split(data, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 7 {
			continue
		}
		r := RsAPIRow{f[0], f[1], f[2], f[3], f[4], f[5], f[6]}
		rows = append(rows, r)
		by[r.Library+"|"+r.Name] = r
	}
	return rows, by
}

// RustAPIRows returns the table (tests).
func RustAPIRows() []RsAPIRow { return append([]RsAPIRow(nil), rsAPIRows...) }

// rsAPIUsed records the rows the pass looked up (tests: every read row of
// the table is reached by some lookup of the code).
var rsAPIUsed func(id string)

// SetRustAPIHook sets a hook told the id of every table row a lookup finds
// (tests).
func SetRustAPIHook(hook func(id string)) (restore func()) {
	prior := rsAPIUsed
	rsAPIUsed = hook
	return func() { rsAPIUsed = prior }
}

// rsAPI returns the row of a library item by name.
func rsAPI(library, name string) (RsAPIRow, bool) {
	r, ok := rsAPIByName[library+"|"+name]
	if ok && rsAPIUsed != nil {
		rsAPIUsed(r.ID)
	}
	return r, ok
}

// rsCommandMethod classes a `Command` method (a builder call or a derive
// key that is no magic key).
func rsCommandMethod(name string) (RsAPIRow, bool) { return rsAPI("clap_builder", "Command::"+name) }

// rsDeriveKey classes a key of a clap derive attribute: a magic key of
// clap_derive, else the `Command` method of its name.
func rsDeriveKey(name string) (RsAPIRow, bool) {
	if r, ok := rsAPI("clap_derive", name); ok && r.Kind == "derive key" {
		return r, true
	}
	return rsCommandMethod(name)
}

// rsRowIn reports whether a row's claim rows name id.
func (r RsAPIRow) has(id string) bool {
	for _, x := range strings.Split(r.Rows, ", ") {
		if x == id {
			return true
		}
	}
	return false
}
