package secretclass

import (
	"errors"
	"regexp"
)

// quotedParts finds the parts of an error text that quote the file: from the
// first quotation mark of a kind to the last one, because the quoted text can
// hold such a mark itself.
var quotedParts = regexp.MustCompile("'.*'|\".*\"|`.*`")

// ParseError gives the error of a parser without the text it quotes from the
// file. A file that cannot be parsed can hold a password at the very place the
// parser stopped (PASSWORD: *Summer is an alias in YAML), and the error is
// stored and shown.
func ParseError(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(quotedParts.ReplaceAllString(err.Error(), "(text left out)"))
}
