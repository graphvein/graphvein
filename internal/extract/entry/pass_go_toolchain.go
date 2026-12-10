package entry

// GoToolchainRow is one toolchain row of the Go entry claims (the go
// command's rules for which files and versions make the program; section
// "Toolchain rows" of docs/contract/claims/entry-go.md): handled (the rows
// read it; Fixtures test it), refused (the version, file or registration
// is not claimed as a fact; Fixtures test it) or environment (a standing
// environment row or an assumption, named in Env).
type GoToolchainRow struct {
	ID, Class string
	// Fixtures are directories under testdata/fixtures that exercise the
	// row (empty for an environment row).
	Fixtures []string
	Env      string
}

// GoToolchain lists the toolchain rows GT-1..GT-24; TestEntryToolchainGo
// keeps it 1:1 with the claim file and checks every fixture exists.
var GoToolchain = []GoToolchainRow{
	{"GT-1", "handled", []string{"entry-go-round0/revego-r3", "entry-go-round0/revego2-a5"}, ""},
	{"GT-2", "handled", []string{"entry-go-round0/revego2-a9a", "entry-go-round0/revego2-a9b", "entry-go-round0/revego2-a9c", "entry-go-round0/revego2-b2"}, ""},
	{"GT-3", "handled", []string{"entry-go-closed/ca16", "entry-go-round0/cf-buildtype"}, ""},
	{"GT-4", "handled", []string{"entry-go-round0/revego-r7", "entry-go-round0/revego2-v-r7", "entry-go-round0/cf-buildtype", "entry-go-round0/gf8-nevertag"}, ""},
	{"GT-5", "handled", []string{"entry-go-round0/revego2-v-r7"}, ""},
	{"GT-6", "handled", []string{"entry-go-round0/revego2-v-r7", "entry-go-round0/cf-buildtype"}, ""},
	{"GT-7", "handled", []string{"entry-go-round0/revego2-a13", "entry-go-round0/vf2-cgonever"}, ""},
	{"GT-8", "handled", []string{"entry-go-round0/revego-r7", "entry-go-round0/revego2-a13", "entry-go-round0/cf-buildtype"}, ""},
	{"GT-9", "handled", []string{"entry-go-round0/revego-r13a", "entry-go-round0/cf-initexec", "entry-go-round0/cf-initlater", "entry-go-round0/cf-initprog", "entry-go-round0/rg2-cgoinit", "entry-go-round0/rg2-cgoinit2"}, ""},
	{"GT-10", "handled", []string{"entry-go-round0/revego2-a14c"}, ""},
	{"GT-11", "handled", []string{"entry-go-toolchain/gt11"}, "EA-1 (//go:linkname)"},
	{"GT-12", "handled", []string{"entry-go-round0/revego-r1"}, ""},
	{"GT-13", "refused", []string{"entry-go-closed/ca14o"}, ""},
	{"GT-14", "handled", []string{"entry-go-round0/revego2-a14a", "entry-go-round0/revego2-a14b", "entry-go-round0/cf-replfork", "entry-go-round0/cf-replver", "entry-go-round0/cf-replnoop", "entry-go-round0/vf2-argsnested"}, "EA-2 (a replace with a directory or another module)"},
	{"GT-15", "refused", []string{"entry-go-closed/ca14x"}, ""},
	{"GT-16", "handled", []string{"entry-go-toolchain/gt16"}, ""},
	{"GT-17", "handled", []string{"entry-go-toolchain/gt17"}, ""},
	{"GT-18", "handled", []string{"entry-go-toolchain/gt18"}, ""},
	{"GT-19", "handled", []string{"entry-go-toolchain/gt19"}, "GT-20 (files go generate would write but the repository does not hold)"},
	{"GT-20", "environment", nil, "standing environment row: GOWORK, GOFLAGS (-modfile, -overlay, -tags, -mod=mod), the target and cgo as GT-8, generated files committed"},
	{"GT-21", "handled", []string{"entry-go-round0/revego2-a14c", "entry-go-closed/ca14w", "entry-go-round0/cf-workvendor", "entry-go-round0/vf2-sdkworkjs", "entry-go-round0/vf2-sdkmainjs", "entry-go-round0/gf8-cobrawork", "entry-go-round0/gf8-cobramain", "entry-go-round0/vf2-argswork"}, "EA-2 (a vendor directory next to the go.work)"},
	{"GT-22", "handled", []string{"entry-go-toolchain/gt22a", "entry-go-toolchain/gt22b", "entry-go-round0/cf-vendored", "entry-go-round0/cf-workvendor"}, "EA-2 (vendored library code)"},
	{"GT-23", "handled", []string{"entry-go-round0/revego-r1"}, "GT-20 (GONOSUMDB, GOPRIVATE, -insecure)"},
	{"GT-24", "handled", []string{"entry-go-toolchain/gt24", "entry-go-round0/revego-r12"}, "EA-2 (a release inside an audited line that was not read)"},
}
