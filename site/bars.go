package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A docs page can hold a table of shares between these two lines: one project
// per row, one column per version. GitHub shows the table; the site draws it
// as bars. The page stays the only source of the numbers.
const (
	barsStart = "<!-- site:bars -->"
	barsEnd   = "<!-- /site:bars -->"
)

var (
	barsBlock = regexp.MustCompile(`(?s)` + barsStart + `(.*?)` + barsEnd)
	barsRow   = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	barsCell  = regexp.MustCompile(`(?s)<t[hd][^>]*>(.*?)</t[hd]>`)
	barsShare = regexp.MustCompile(`^(\d+) of (\d+) \((\d+)%\)$`)
)

// bars replaces the tables of shares of a rendered page.
func (s *site) bars(page string) (string, error) {
	var failed error
	out := barsBlock.ReplaceAllStringFunc(page, func(block string) string {
		b, err := drawBars(block)
		if err != nil && failed == nil {
			failed = err
		}
		return b
	})
	return out, failed
}

func drawBars(table string) (string, error) {
	var rows [][]string
	for _, r := range barsRow.FindAllStringSubmatch(table, -1) {
		var cells []string
		for _, c := range barsCell.FindAllStringSubmatch(r[1], -1) {
			cells = append(cells, strings.TrimSpace(c[1])) // rendered HTML
		}
		rows = append(rows, cells)
	}
	if len(rows) < 2 || len(rows[0]) < 2 {
		return "", fmt.Errorf("a site:bars block needs a table with a row of versions and a row per project")
	}
	var b strings.Builder
	b.WriteString("<ul class=\"fbars\">\n")
	for _, row := range rows[1:] {
		if len(row) != len(rows[0]) {
			return "", fmt.Errorf("site:bars: a row has %d cells, the first row %d", len(row), len(rows[0]))
		}
		fmt.Fprintf(&b, "<li><b>%s</b>\n", row[0])
		for i, cell := range row[1:] {
			class := "fb"
			if i == len(row)-2 {
				class = "fb now"
			}
			if pendingMark.MatchString(cell) {
				fmt.Fprintf(&b, "<span class=\"%s\"><small>%s</small> <span class=\"fbar\" aria-hidden=\"true\"></span> <strong class=\"open\">%s</strong></span>\n", class, rows[0][i+1], cell)
				continue
			}
			m := barsShare.FindStringSubmatch(cell)
			if m == nil {
				return "", fmt.Errorf("site:bars: %q is not written as \"3 of 4 (75%%)\"", cell)
			}
			part, _ := strconv.Atoi(m[1])
			all, _ := strconv.Atoi(m[2])
			share, _ := strconv.Atoi(m[3])
			if all == 0 || part > all || share != (200*part+all)/(2*all) {
				return "", fmt.Errorf("site:bars: %q does not add up", cell)
			}
			fmt.Fprintf(&b, "<span class=\"%s\"><small>%s</small> <span class=\"fbar\" aria-hidden=\"true\"><i class=\"p%d\"></i></span> <strong>%d%%</strong> <small>%s of %s</small></span>\n",
				class, rows[0][i+1], share, share, m[1], m[2])
		}
		b.WriteString("</li>\n")
	}
	b.WriteString("</ul>")
	return b.String(), nil
}

// barCSS holds the width of each share: the content security policy allows
// no style attribute.
func barCSS() string {
	var b strings.Builder
	for p := 0; p <= 100; p++ {
		fmt.Fprintf(&b, ".fbar .p%d{width:%d%%}\n", p, p)
	}
	return b.String()
}
