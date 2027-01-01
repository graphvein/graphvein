// Package shownhash writes the hash of a text for an answer. A plain hash tells
// whoever has the rest of a text whether a guess of its hidden part is right
// (ADR 0157, HM-6); with a key that only this program has, it can't.
package shownhash

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// key is made anew by every program that answers.
var key = func() []byte {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic(err) // no answer may hold a hash without a key
	}
	return k
}()

// show is keyed; only Plain, for tests, changes it.
var show = keyed

// Of is the stored hash of a text as an answer may hold it: equal for equal
// texts while the program runs, and of no use to anyone else.
func Of(hash string) string {
	if hash == "" {
		return ""
	}
	return show(hash)
}

func keyed(hash string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(hash))
	return "keyed:" + hex.EncodeToString(m.Sum(nil))
}

// textHash is a hash as contract.ContentHash writes it.
var textHash = regexp.MustCompile(`"sha256:[0-9a-f]{64}"`)

// In is an encoded answer with every hash of a text as Of gives it. It is for
// answers that hold whole stored records.
func In(answer []byte) []byte {
	return textHash.ReplaceAllFunc(answer, func(m []byte) []byte {
		return []byte(`"` + Of(string(m[1:len(m)-1])) + `"`)
	})
}

// Plain makes Of give the hash itself until the returned function is called,
// for tests that compare whole answers.
func Plain() (restore func()) {
	was := show
	show = func(hash string) string { return hash }
	return func() { show = was }
}

// Keyed makes Of give keyed hashes again, for a test in a package that runs
// with Plain, until the returned function is called.
func Keyed() (restore func()) {
	was := show
	show = keyed
	return func() { show = was }
}
