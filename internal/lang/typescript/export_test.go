package typescript

// WriteStructureExtraFiles lets the external test package write the
// fixture cases the repository cannot store (structureExtraFiles).
var WriteStructureExtraFiles = writeStructureExtraFiles

// StructureRows and UnreadForms expose the contract table and the
// default-branch forms to TestTypeScriptStructureContract, which runs the
// indexer and so lives in the external test package.
var StructureRows, UnreadForms = structureRows, unreadForms

// SetStructureTagHook installs (or, with nil, removes) the hook every
// branch of the contract reports its row to.
func SetStructureTagHook(hook func(row string)) { structureTagHook = hook }

// BridgeRows exposes the bridge contract table to
// TestTypeScriptBridgesContract.
var BridgeRows = bridgeRows

// SetBridgeTagHook installs (or, with nil, removes) the hook every branch
// of the bridge contract reports its row to.
func SetBridgeTagHook(hook func(row string)) { bridgeTagHook = hook }

// SvelteKitRows exposes the SvelteKit generated configuration contract
// table to TestSvelteKitContract.
var SvelteKitRows = svelteKitRows

// SetSvelteKitTagHook installs (or, with nil, removes) the hook every
// branch of the SvelteKit contract reports its row to.
func SetSvelteKitTagHook(hook func(row string)) { svelteKitTagHook = hook }

// RequireRows and RequireUnreadForms expose the CommonJS require and
// module-alias tables and their default-branch forms to
// TestCommonJSRequireContract.
var RequireRows, RequireUnreadForms = func() []struct{ ID, Claim string } {
	out := make([]struct{ ID, Claim string }, len(requireRows))
	for i, r := range requireRows {
		out[i] = struct{ ID, Claim string }{r.ID, r.Claim}
	}
	return out
}(), requireUnreadForms

// SetRequireTagHook installs (or, with nil, removes) the hook every branch
// of the require rows reports its row to.
func SetRequireTagHook(hook func(row string)) { requireTagHook = hook }

// PublishedConfigProblems lists what is wrong with published_configs.json, by
// package: releases out of order or overlapping, a name without its file.
func PublishedConfigProblems() map[string][]string {
	out := map[string][]string{}
	for name, releases := range publishedConfigs() {
		last := [3]int{-1}
		for _, p := range releases {
			from, a := releaseNumbers(p.From)
			to, b := releaseNumbers(p.To)
			if !a || !b || !notAfter(from, to) || notAfter(from, last) {
				out[name] = append(out[name], "releases "+p.From+" to "+p.To+" are out of order")
			}
			last = to
			for file, data := range p.Files {
				if _, err := readConfigRaw(file, data); err != nil {
					out[name] = append(out[name], file+": "+err.Error())
				}
			}
			for _, file := range p.Names {
				if p.Files[file] == nil {
					out[name] = append(out[name], "no file "+file)
				}
			}
		}
	}
	return out
}

// SetCallerTagHook lets tests observe the rows of docs/lang/callers.md.
func SetCallerTagHook(hook func(string)) { callerTagHook = hook }
