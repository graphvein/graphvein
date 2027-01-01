package server

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/graphvein/graphvein/internal/extract/notread"
)

// This file says in a file's first sheet what Graphvein could not read (row
// XL-3 of docs/contract/claims/export.md): one sentence per cause, with what it
// means for the reader. The counts are those of GET /api/v0/unread.

// unreadCause is one cause: its name in the column "Name", the same in every
// workbook, how its places are counted, and its sentence.
type unreadCause struct {
	name      string
	count     func(r *unreadResponse) int
	one, many string
	means     string
}

var unreadRoutes = []unreadCause{
	{"Paths of routes", func(r *unreadResponse) int { return r.RoutePaths.Unplaced.Total }, "1 route has no full path, because the code does not fix what stands in front of it.", "%d routes have no full path, because the code does not fix what stands in front of them.", "“…” marks the part that is not known."},
	{"Routes made while the program runs", func(r *unreadResponse) int { return r.RoutePaths.Dynamic.Total }, "1 place builds the path or method of a route while the program runs.", "%d places build the path or method of a route while the program runs.", "Such routes can be missing or incomplete."},
	{"Files with routes", func(r *unreadResponse) int { return r.RoutePaths.RouterForms.Total }, "1 file registers routes in a way that Graphvein does not read.", "%d files register routes in a way that Graphvein does not read.", "Their routes can be missing."},
	{"Groups of routes", func(r *unreadResponse) int { return r.RoutePaths.MountsUnresolved.Total }, "1 place attaches a group of routes in a way that Graphvein could not read.", "%d places attach a group of routes in a way that Graphvein could not read.", "Routes behind them can be missing or listed without their full path."},
	{"Routes without a path", func(r *unreadResponse) int { return r.RoutePaths.RoutesWithheld.Total }, "1 route is listed without a path, because requests may not reach it there.", "%d routes are listed without a path, because requests may not reach them there.", ""},
	{"Registrations that are not listed", func(r *unreadResponse) int { return r.RoutePaths.RegistrationsNotStored.Total }, "1 registration of a route was found that is not listed as a route.", "%d registrations of routes were found that are not listed as routes.", "WebSocket routes are one example."},
	{"Servers with few routes", func(r *unreadResponse) int { return r.RoutePaths.FewRoutes.Total }, "1 file creates a server in a package with at most one listed route.", "%d files create a server in a package with at most one listed route.", "Routes can be missing."},
	{"Errors while routes were read", func(r *unreadResponse) int { return r.RoutePaths.Failed.Total }, "1 error occurred while Go routes were read.", "%d errors occurred while Go routes were read.", "Routes can be missing."},
}

var unreadCalls = []unreadCause{
	{"Addresses of calls", func(r *unreadResponse) int { return r.ClientCalls.Dynamic.Total + r.ClientCalls.Wrapper.Total }, "1 call has an address or method that Graphvein could not read.", "%d calls have an address or method that Graphvein could not read.", "They can reach routes for which no caller is listed."},
	{"Paths of calls", func(r *unreadResponse) int { return r.ClientCalls.PathAsSent.Total }, "1 call has // or a dot segment in its path, so the server decides which route answers.", "%d calls have // or a dot segment in their path, so the server decides which route answers.", ""},
}

// unreadLinks are the calls as the workbook of the links speaks of them.
var unreadLinks = []unreadCause{
	{unreadCalls[0].name, unreadCalls[0].count, unreadCalls[0].one, unreadCalls[0].many, "Links can be missing."},
}

// unreadFileCauses hold for every workbook. Files that are no code, such as
// images, change nothing for a reader and are left out.
var unreadFileCauses = []unreadCause{
	{"Files not read", func(r *unreadResponse) int {
		n := 0
		for _, c := range r.Files.NotRead.ByCategory {
			if c.Category != categoryNotCode {
				n += c.Count
			}
		}
		return n
	}, "1 file could not be read.", "%d files could not be read.", "What they hold is not in this file."},
	{"Files with unread syntax", func(r *unreadResponse) int { return r.Files.SyntaxErrors.Total }, "1 file has syntax that Graphvein can't read yet.", "%d files have syntax that Graphvein can't read yet.", "Some of what they hold can be missing."},
	{"Files read in part", func(r *unreadResponse) int { return r.distinct.notes }, "1 file has code or settings that Graphvein does not read.", "%d files have code or settings that Graphvein does not read.", "Some of what they hold can be missing."},
	{"Folders, links and files not opened", func(r *unreadResponse) int { return r.Files.ScannerGaps.Total }, "1 folder, link or file could not be opened or was not followed.", "%d folders, links or files could not be opened or were not followed.", "What they hold is not in this file."},
}

// notReadSheets are the areas of libraries found and not read that leave the
// sheets of a workbook incomplete (row FN-S11). The decision records depend on
// none.
var notReadSheets = map[string][]string{
	"security":  {lineOwnRouters, notread.AreaHTTPRoutes, notread.AreaRPC, notread.AreaORM, notread.AreaMigrations, notread.AreaQueries, notread.AreaRequests, notread.AreaOutside},
	"routes":    {lineOwnRouters, lineGenerated, notread.AreaHTTPRoutes, notread.AreaRPC, notread.AreaMessages, notread.AreaRequests},
	"tables":    {notread.AreaORM, notread.AreaMigrations, notread.AreaQueries},
	"links":     {lineOwnRouters, lineGenerated, notread.AreaHTTPRoutes, notread.AreaRPC, notread.AreaJobs, notread.AreaMessages, notread.AreaRequests, notread.AreaOutside},
	"decisions": nil,
}

func (b *bookBuilder) unread(scope string, causes ...[]unreadCause) error {
	req, err := parseUnread(url.Values{"scope": {scope}, "limit": {strconv.Itoa(1)}})
	if err != nil {
		return err
	}
	page, err := unreadRead(b.ctx, b.h, b.rd, b.runs, req)
	if err != nil {
		return err
	}
	for _, l := range page.libraries.Lines {
		if slices.Contains(notReadSheets[b.req.Workbook], l.ID) {
			var files any
			if l.Files > 0 {
				files = l.Files
			}
			b.notRead = append(b.notRead, aboutRow{"What was not read", l.Title, l.sentence(), files})
		}
	}
	for _, list := range causes {
		for _, c := range list {
			b.missing(c.name, c.count(&page), c.one, c.many, c.means)
		}
	}
	return nil
}
