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
