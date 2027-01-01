package server

import (
	"bytes"
	"encoding/json"
	"regexp"
)

// Stored messages name rows of the claim contracts, which nobody who reads a
// page knows: "(row SQ-A1)", "(ADR 0065)". A page shows them without.
var (
	// readKeys are the members of an answer that people read. Code, paths and
	// identities stand under others and stay as they are.
	readKeys = regexp.MustCompile(`"(?:reason|message|text|title|detail|full|note|about|meaning)":"(?:[^"\\]|\\.)*"`)
	rowName  = `(?:[A-Z]{1,3}-[A-Z]{0,2}[0-9]+[a-z]?|D)`
	rowMark  = `(?:(?:rows?|assumptions?) ` + rowName + `(?:(?:, | and | to )` + rowName + `)*(?:'s form)?|[A-Z]{1,3}-[A-Z]{1,2}[0-9]+[a-z]?|ADR [0-9]{4})`
	// aloneMark is a mark in brackets of its own, leadMark one with more words
	// behind it, lastMark one behind them.
	aloneMark = regexp.MustCompile(` ?\(` + rowMark + `(?:: D)?\)`)
	leadMark  = regexp.MustCompile(`\(` + rowMark + `[:;,] `)
	lastMark  = regexp.MustCompile(`[;,] ` + rowMark + `\)`)
	readsMark = regexp.MustCompile(`\(row ` + rowName + ` reads `)
	contracts = regexp.MustCompile(` ?\[contract [^\]"]+\]`)
	outside   = regexp.MustCompile(` (?:are|is) outside the structural claim contract and claim nothing`)
)

// plainMessage is a stored message as people read it.
func plainMessage(text string) string {
	text = aloneMark.ReplaceAllString(text, "")
	text = leadMark.ReplaceAllString(text, "(")
	text = lastMark.ReplaceAllString(text, ")")
	text = readsMark.ReplaceAllString(text, "(Graphvein reads ")
	text = contracts.ReplaceAllString(text, "")
	return outside.ReplaceAllString(text, " aren't read")
}

// plainAnswer is an answer whose stored messages are written plain.
type plainAnswer struct{ body any }

func (p plainAnswer) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(p.body)
	if err != nil || !bytes.Contains(data, []byte("(row")) && !bytes.Contains(data, []byte("(ADR")) && !bytes.Contains(data, []byte("(assumption")) && !bytes.Contains(data, []byte("contract")) && !rowBracket.Match(data) {
		return data, err
	}
	return readKeys.ReplaceAllFunc(data, func(member []byte) []byte { return []byte(plainMessage(string(member))) }), nil
}

var rowBracket = regexp.MustCompile(`[(;] ?[A-Z]{1,3}-[A-Z]{1,2}[0-9]`)
