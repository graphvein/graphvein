package parse

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// scannerAudit is one grammar's reading for ADR 0115: do the loops of its
// hand-written scanner end? The runtime stops a guest in any loop, so a wrong
// answer costs one file, not the run; the reading says which grammars can
// be slow, and it has to be done before the runtime's interruption could
// ever be dropped.
type scannerAudit struct {
	// module is the digest of the embedded module, archive that of the
	// source archive it was built from, source the archive's repository.
	module, archive, source string
	// scanner holds the digests of the scanner sources that were read.
	scanner map[string]string
	loops   string
}

var scannerAudits = map[string]scannerAudit{
	"angular": {
		module:  "343253fe664ecd1c20d49ccfe19991fc5f75a6fbe2834d5642c90da20755d96a",
		archive: "5457e3f5d054287715c6acc6a46e24127976ea315da26c451dbccb0677d3fe20",
		source:  "tree-sitter-angular",
		scanner: map[string]string{
			"src/scanner.c": "c0d9ac5cb9f572bf3f562ac32f88440a83f0733d3828cc357391aa0d37242ff5",
			"src/tag.h":     "7a90579942cd2c3d286b1cf2677361660095266b1b544746241a6459870cd76c",
		},
		loops: "text and comment loops run while there is a character; the others count to a stored number",
	},
	"c_sharp": {
		module:  "9075c0442ff28ddd2d0c368994aad2b26de4d79f08df5a22383290ef46208bcf",
		archive: "9628b164369071019368618bdefa446f0aab8acaac47b75d5dfb209e93b8903b",
		source:  "tree-sitter-c-sharp",
		scanner: map[string]string{
			"src/scanner.c": "00920daa0fdf3050d441475e8effe996b60ee8acc1bdbcbbc4c83d56a6987705",
		},
		loops: "content loops run while there is a character and advance in every branch; the others need a quote, brace or `$`",
	},
	"dart": {
		module:  "ff84ee67832448ba4187f05adb9c991c3bbd7e1fc4e8f5761f94c6daa22e302b",
		archive: "7d9f51b4ff20756a21935ce69a2386e6db1e2fda325835d41790e745270e0db8",
		source:  "tree-sitter-dart",
		scanner: map[string]string{
			"src/scanner.c": "07a7b7818b175e9460523e705dd88d20f7b5141bac95c593d4426e6d52284996",
		},
		loops: "every branch advances or returns, character 0 returns; reads to the next quote, `$`, backslash or line end and may then fail",
	},
	"go": {
		module:  "3eef299c8991a276d15b2fca2febe188a50ce74faa7c91a2f795042ae3bb78bf",
		archive: "2dc241b97872c53195e01b86542b411a3c1a6201d9c946c78d5c60c063bba1ef",
		source:  "tree-sitter-go",
		scanner: nil,
		loops:   "no external scanner",
	},
	"java": {
		module:  "bdafeee7af6963461de9498f22f9e0a1893a2196bb410f20941a55fab0e24e88",
		archive: "cb199e0faae4b2c08425f88cbb51c1a9319612e7b96315a174a624db9bf3d9f0",
		source:  "tree-sitter-java",
		scanner: nil,
		loops:   "no external scanner",
	},
	"javascript": {
		module:  "38f63ccc79cffc50e737b7eb8b36b63700e2a890a21e5e43cfd9059c22ac69a9",
		archive: "9712fc283d3dc01d996d20b6392143445d05867a7aad76fdd723824468428b86",
		source:  "tree-sitter-javascript",
		scanner: map[string]string{
			"src/scanner.c": "b3d3f64284d97bf80749c026862427782cf7ecc0b7dc094e6698ab311c9a42c7",
		},
		loops: "each iteration advances and leaves on character 0",
	},
	"python": {
		module:  "0b4396e688a08f9d2c6a11de2b018bdda63eef7b59497ee1fd56481cc96f5423",
		archive: "4609a3665a620e117acf795ff01b9e965880f81745f287a16336f4ca86cf270c",
		source:  "tree-sitter-python",
		scanner: map[string]string{
			"src/scanner.c": "6db82134ac2d4c90a1a1475487a625cface02662ebda9b7478cad9c7147e9afe",
		},
		loops: "string loops run while there is a character; the indentation loop breaks at the end of input",
	},
	"rust": {
		module:  "2cdd61ffe54efabf991b04f8ef9915e60822e8bd61e5f0fd677aa84061346ade",
		archive: "061e90a539a55a6aa65dceb0ad6425c50ab1a6e3e6d4ba430e2795ed4550f10e",
		source:  "tree-sitter-rust",
		scanner: map[string]string{
			"src/scanner.c": "9609a2f92dbb7c32bc056fd8fb94e5478428f04496696aa08b048a9b66caf283",
		},
		loops: "string, raw string and comment loops test the end of input; the others need a digit, `#` or white space",
	},
	"tsx": {
		module:  "172b6124c4490165dfb210025ea113224c675c46d870a8c32e08391a45f4cad9",
		archive: "2c4ce711ae8d1218a3b2f899189298159d672870b5b34dff5d937bed2f3e8983",
		source:  "tree-sitter-typescript",
		scanner: map[string]string{
			"common/scanner.h":  "da66ef2bd14a3f7ea743e25ba068c6c9aae2c3509db200ff80c4a0e6116e564c",
			"tsx/src/scanner.c": "d563cd30b2f39718c9ae4292795c5ce03a2ad01954ba3a86ef84c2781a736673",
		},
		loops: "as javascript; the patch of ADR 0152 moves a case and adds a test, no loop",
	},
	"typescript": {
		module:  "8921f5003f585206b1d967e205270b786edac6d15e312cb9de6c0a0f802d0cd5",
		archive: "2c4ce711ae8d1218a3b2f899189298159d672870b5b34dff5d937bed2f3e8983",
		source:  "tree-sitter-typescript",
		scanner: map[string]string{
			"common/scanner.h":         "da66ef2bd14a3f7ea743e25ba068c6c9aae2c3509db200ff80c4a0e6116e564c",
			"typescript/src/scanner.c": "9125013b42cb888379d9be909f1d73dfb75a37626c2cdbf4122718a2b431a6d3",
		},
		loops: "as javascript; the patch of ADR 0152 moves a case and adds a test, no loop",
	},
}

// TestScannerAuditIsCurrent fails when a grammar is added or changed without
// reading its scanner again: read the sources of the new archive, then
// record their digests and what ends each loop.
func TestScannerAuditIsCurrent(t *testing.T) {
	type provenance struct {
		archive  string
		scanners []string
	}
	sources := map[string]provenance{}
	read := func(name string, v any) {
		data, err := os.ReadFile(filepath.Join("grammars", name))
		if err == nil {
			err = json.Unmarshal(data, v)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var registry struct {
		Grammars []struct {
			Name     string
			Archive  string `json:"archive_sha256"`
			Scanners []string
		}
	}
	read("grammar-registry.json", &registry)
	for _, g := range registry.Grammars {
		sources[g.Name] = provenance{g.Archive, g.Scanners}
	}
	// The grammars built outside that registry replace its rows.
	builds, err := filepath.Glob(filepath.Join("grammars", "*-build.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range builds {
		var build struct {
			Grammar struct {
				Name     string
				Archive  string `json:"source_sha256"`
				Scanners []string
			}
			Module string `json:"asset_sha256"`
		}
		read(filepath.Base(path), &build)
		sources[build.Grammar.Name] = provenance{build.Grammar.Archive, build.Grammar.Scanners}
		if checksums[build.Grammar.Name] != build.Module {
			t.Errorf("%s: the loader's digest is not the build's", build.Grammar.Name)
		}
	}
	for language, digest := range checksums {
		audit, ok := scannerAudits[language]
		if !ok || audit.loops == "" {
			t.Errorf("%s: the scanner was not read", language)
			continue
		}
		if audit.module != digest {
			t.Errorf("%s: the module changed since its scanner was read", language)
		}
		source, ok := sources[language]
		if !ok || audit.archive != source.archive {
			t.Errorf("%s: the scanner was read in another source archive", language)
		}
		for _, file := range source.scanners {
			if audit.scanner[file] == "" {
				t.Errorf("%s: %s was not read", language, file)
			}
		}
		if len(source.scanners) == 0 && len(audit.scanner) > 0 {
			t.Errorf("%s: read a scanner the grammar does not have", language)
		}
	}
	if len(scannerAudits) != len(checksums) {
		t.Errorf("%d grammars read, %d embedded", len(scannerAudits), len(checksums))
	}
}

// TestScannerAuditSources compares the recorded digests with the sources:
// GRAPHVEIN_GRAMMAR_SOURCES is a folder of the unpacked archives, each named
// after its repository and next to its archive (<repository>.tgz).
func TestScannerAuditSources(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_GRAMMAR_SOURCES")
	if dir == "" {
		t.Skip("GRAPHVEIN_GRAMMAR_SOURCES is not set")
	}
	digest := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256(data))
	}
	for language, audit := range scannerAudits {
		if digest(filepath.Join(dir, audit.source+".tgz")) != audit.archive {
			t.Errorf("%s: another archive", language)
		}
		var files []string
		for file := range audit.scanner {
			files = append(files, file)
		}
		slices.Sort(files)
		for _, file := range files {
			if digest(filepath.Join(dir, audit.source, filepath.FromSlash(file))) != audit.scanner[file] {
				t.Errorf("%s: %s differs from the one read", language, file)
			}
		}
	}
}
