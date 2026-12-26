package clients

// PageAddressRows lists the rows of the claim table of
// docs/extract/clients.md, "Page addresses, build constants, class fields
// and interceptor writes (T137)", in table order (TestPageAddressContract
// keeps the two 1:1 and reaches every row).
var PageAddressRows = []string{
	"BV-1", "BV-U",
	"PB-1", "PB-2", "PB-U",
	"SJ-1", "SJ-U",
	"CF-1", "CF-2", "CF-3", "CF-U",
	"IW-1", "IW-2", "IW-3", "IW-4", "IW-5", "IW-6", "IW-U",
}

var pageTagHook func(row string)

// SetPageAddressTagHook installs (or, with nil, removes) the hook every
// branch of the rows of PageAddressRows reports its row to. Tests only.
func SetPageAddressTagHook(hook func(row string)) { pageTagHook = hook }

func pageTag(row string) {
	if pageTagHook != nil {
		pageTagHook(row)
	}
}
