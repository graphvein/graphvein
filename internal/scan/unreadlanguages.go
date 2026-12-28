package scan

import (
	"path"
	"strings"
)

// programLanguages names the programming languages without a reader by file
// extension (row CR-56 of docs/contract/claims/couldnt-read.md). Style sheets,
// queries and build files are not in it: nothing in them is a route, a call or
// a function of the map.
var programLanguages = map[string]string{
	".vue": "Vue", ".svelte": "Svelte", ".astro": "Astro", ".php": "PHP", ".rb": "Ruby", ".kt": "Kotlin", ".swift": "Swift", ".scala": "Scala",
	".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++", ".cxx": "C++", ".hh": "C++", ".hpp": "C++", ".clj": "Clojure", ".cljs": "Clojure", ".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang",
	".fs": "F#", ".hs": "Haskell", ".jl": "Julia", ".lua": "Lua", ".m": "Objective-C", ".mm": "Objective-C", ".ml": "OCaml", ".nim": "Nim", ".pl": "Perl", ".pm": "Perl", ".r": "R", ".vb": "Visual Basic",
	".zig": "Zig", ".elm": "Elm", ".coffee": "CoffeeScript", ".groovy": "Groovy", ".sol": "Solidity",
}

// UnreadLanguage is the programming language of a file Graphvein has no
// reader for, by its extension; empty for every other file.
func UnreadLanguage(file string) string { return programLanguages[strings.ToLower(path.Ext(file))] }
