package clients

// BaseRows lists the rows of the claim table of docs/extract/clients.md,
// "Base addresses that are not read", in table order (TestBaseContract keeps
// the two 1:1 and reaches every row).
var BaseRows = []string{"AB-1", "AB-2", "AB-3", "AB-4", "AB-5", "AB-6"}

var baseTagHook func(row string)

// SetBaseTagHook installs (or, with nil, removes) the hook every branch of
// the rows of BaseRows reports its row to. Tests only.
func SetBaseTagHook(hook func(row string)) { baseTagHook = hook }

func baseTag(row string) {
	if baseTagHook != nil {
		baseTagHook(row)
	}
}
