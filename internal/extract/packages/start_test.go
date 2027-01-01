package packages

import (
	"reflect"
	"strings"
	"testing"
)

// TestStartAttributes covers what a component's role is read from (ADR 0156):
// the commands that start it, without the values they set, and program entries.
func TestStartAttributes(t *testing.T) {
	got := npmCommands(map[string]any{
		"start":  `cross-env NODE_ENV=production API_KEY="two words" node dist/index.js`,
		"dev":    `sh -c 'TOKEN=abc next dev'`,
		"build":  "tsc",
		"deploy": 7,
		"serve":  "A=1",
	})
	if want := map[string]any{"start": "node dist/index.js", "dev": "sh -c 'next dev'"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commands: %v, want %v", got, want)
	}
	if long := npmCommands(map[string]any{"start": "node " + strings.Repeat("a ", 200)})["start"].(string); len([]rune(long)) != npmCommandLength+1 {
		t.Errorf("a long command keeps %d characters", len([]rune(long)))
	}
	for text, want := range map[string]bool{
		"public class A {\n  public static void main(String[] a) {}\n}": true,
		"fun main() {\n}":                          true,
		"suspend fun main(args: Array<String>) {}": true,
		"@SpringBootApplication\nclass A {}":       false,
		"  // public static void main(String[] a)": false,
		"fun mainMenu() {}":                        false,
	} {
		if jvmMain.MatchString(text) != want {
			t.Errorf("program entry in %q: want %v", text, want)
		}
	}
	for text, want := range map[string]bool{
		`    id("com.android.application")`:                           true,
		`    id 'com.android.application' version '8.1.0'`:            true,
		`    alias(libs.plugins.android.application)`:                 true,
		`    id("com.android.application") version "8.1" apply false`: false,
		`    id("com.android.library")`:                               false,
		`    // id("com.android.application")`:                        false,
	} {
		if androidApp.MatchString(text) != want {
			t.Errorf("Android application in %q: want %v", text, want)
		}
	}
}
