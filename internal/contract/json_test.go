package contract

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// TestUniqueValueDecodes checks the one-pass decoding against encoding/json's.
func TestUniqueValueDecodes(t *testing.T) {
	for _, data := range []string{`{}`, `[]`, `null`, `true`, `"a\u00e9\ud83d\ude00\ufffd"`, `1.50`, `1e400`, `-0`,
		`{"a":[1,{"b":null,"":[]},"x"],"c":{"d":{}},"e":false}`, ` { "a" : [ ] } `} {
		decoder := json.NewDecoder(bytes.NewReader([]byte(data)))
		decoder.UseNumber()
		var want any
		if err := decoder.Decode(&want); err != nil {
			t.Fatal(err)
		}
		if got, err := uniqueValue([]byte(data)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %#v (%v), want %#v", data, got, err, want)
		}
	}
	for data, want := range map[string]string{
		`{"a":null,"a":1}`:           `invalid JSON object: duplicate key "a"`,
		`[{"b":{"a":1,"\u0061":2}}]`: `invalid JSON object: duplicate key "a"`,
		`{"a":1`:                     "invalid JSON object",
		`{} {}`:                      "invalid JSON object",
		``:                           "invalid JSON object",
	} {
		if _, err := uniqueValue([]byte(data)); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", data, err, want)
		}
	}
}
