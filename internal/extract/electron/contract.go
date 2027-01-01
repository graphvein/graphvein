package electron

// Row is one row of the claim contract of Electron messages
// (docs/extract/electron-ipc.md; docs/contract/claims/electron-ipc.md). Every
// branch that states a fact, or refuses one, reports its row through tag, so
// TestElectronContract can check that the code, both tables and the fixtures
// stay 1:1.
type Row struct {
	ID string
}

// Contract lists the rows in table order; EL-D is the single default branch
// and comes last.
var Contract = []Row{
	{ID: "EL-M1"}, {ID: "EL-M2"}, {ID: "EL-M3"}, {ID: "EL-M4"}, {ID: "EL-M5"}, {ID: "EL-M6"},
	{ID: "EL-S1"}, {ID: "EL-S2"},
	{ID: "EL-P1"}, {ID: "EL-P2"},
	{ID: "EL-N1"}, {ID: "EL-N2"}, {ID: "EL-N3"}, {ID: "EL-N4"}, {ID: "EL-N5"}, {ID: "EL-N6"}, {ID: "EL-N7"}, {ID: "EL-N8"}, {ID: "EL-N9"},
	{ID: "EL-H1"}, {ID: "EL-H2"}, {ID: "EL-H3"},
	{ID: "EL-B1"}, {ID: "EL-B2"}, {ID: "EL-B3"}, {ID: "EL-B4"}, {ID: "EL-B5"}, {ID: "EL-B6"}, {ID: "EL-B7"}, {ID: "EL-B8"},
	{ID: "EL-A1"}, {ID: "EL-A2"}, {ID: "EL-A3"}, {ID: "EL-A4"},
	{ID: "EL-L1"}, {ID: "EL-L2"}, {ID: "EL-L3"}, {ID: "EL-L4"}, {ID: "EL-L5"}, {ID: "EL-L6"}, {ID: "EL-L7"}, {ID: "EL-L8"}, {ID: "EL-L9"}, {ID: "EL-L10"}, {ID: "EL-L11"}, {ID: "EL-L12"}, {ID: "EL-L13"},
	{ID: "EL-U1"}, {ID: "EL-U2"}, {ID: "EL-U3"}, {ID: "EL-U4"}, {ID: "EL-U5"}, {ID: "EL-U6"},
	{ID: "EL-D"},
}

var tagHook func(row string)

// SetTagHook installs (or, with nil, removes) the hook every branch reports
// its row to. Tests only; linking is single-threaded.
func SetTagHook(hook func(row string)) { tagHook = hook }

func tag(row string) {
	if tagHook != nil {
		tagHook(row)
	}
}
