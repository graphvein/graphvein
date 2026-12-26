package clients

// ClientClassRows lists the rows of the claim table of
// docs/extract/clients.md, "Client classes and SWR fetchers (T151)", in
// table order (TestClientClassContract keeps the two 1:1 and reaches every
// row).
var ClientClassRows = []string{
	"KC-1", "KC-2", "KC-3", "KC-4", "KC-5", "KC-6", "KC-7", "KC-8", "KC-U",
	"SK-1", "SK-2", "SK-3", "SK-4", "SK-5", "SK-6", "SK-7", "SK-U",
}

var classTagHook func(row string)

// SetClientClassTagHook installs (or, with nil, removes) the hook every
// branch of the rows of ClientClassRows reports its row to. Tests only.
func SetClientClassTagHook(hook func(row string)) { classTagHook = hook }

func classTag(row string) {
	if classTagHook != nil {
		classTagHook(row)
	}
}
