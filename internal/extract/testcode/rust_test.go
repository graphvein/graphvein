package testcode

import "testing"

// A module that the compiler builds for tests only is test code although it
// starts a server; one that another file of the program declares too is not.
func TestRustModuleTheCompilerLeavesOut(t *testing.T) {
	server := []byte("pub fn stub() { let l = TcpListener::bind(\"127.0.0.1:0\"); }\n")
	for name, c := range map[string]struct {
		sources map[string][]byte
		want    bool
	}{
		"declared for tests only": {map[string][]byte{
			"src/lib.rs": []byte("#[cfg(test)]\nmod support;\n"), "src/support.rs": server}, true},
		"declared below a module for tests": {map[string][]byte{
			"src/lib.rs": []byte("#[cfg(test)]\nmod kit;\n"), "src/kit.rs": []byte("mod support;\n"), "src/kit/support.rs": server}, true},
		"declared by the program too": {map[string][]byte{
			"src/lib.rs": []byte("#[cfg(test)]\nmod support;\n"), "src/main.rs": []byte("mod support;\nfn main() {}\n"), "src/support.rs": server}, false},
		"declared by a program with another file name": {map[string][]byte{
			"src/lib.rs": []byte("#[cfg(test)]\nmod support;\n"), "src/mod.rs": []byte("mod support;\n"), "src/support.rs": server}, false},
		"declaration that no program leads to": {map[string][]byte{
			"src/server.rs": []byte("#[cfg(test)]\n#[path = \"support.rs\"]\nmod support;\n"), "src/support.rs": server}, false},
	} {
		got := false
		for _, f := range Find(Input{Sources: c.sources}) {
			got = got || f.Path == "src/support.rs" || f.Path == "src/kit/support.rs"
		}
		if got != c.want {
			t.Errorf("%s: test code %v, want %v", name, got, c.want)
		}
	}
}
