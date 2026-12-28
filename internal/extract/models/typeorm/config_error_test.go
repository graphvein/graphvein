package typeorm

import (
	"strings"
	"testing"
)

// TestConfigErrorQuotesNothing checks that the reason of a configuration that
// does not parse holds no sign of the file.
func TestConfigErrorQuotesNothing(t *testing.T) {
	d := &discovery{in: Input{Sources: map[string][]byte{"ormconfig.json": []byte(`{"password": Zplanted}`)}}}
	if _, _, why := d.ormconfigJSON("ormconfig.json"); why == "" || strings.Contains(why, "Z") {
		t.Errorf("reason %q", why)
	}
}
