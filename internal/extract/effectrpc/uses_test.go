package effectrpc

import "testing"

// TestEffectUses covers where a name counts as used (row EH-S4).
func TestEffectUses(t *testing.T) {
	in := input(t, map[string]string{"a.ts": `import { Layer } from "effect";
import { Main, Dev, Old, Shadow, Kept, Ns } from "./layers";
export { Old };
type T = typeof Old;
const text = "Old"; // Old
const again = Old2 as typeof Old;
export const all = process.env.X ? Layer.mergeAll(Main, Dev) : Main;
const f = (Shadow: number) => { const Kept = Shadow; return Kept; };
const g = ({ Main: x = Dev }) => ({ Kept, Old: 1, r: Ns.route });
class A extends Ns.Base<Old> { static layer = Main; }
function Old2() { if (text) return; return Dev; }
const h = (() => { if (all) { const Main = 1; f(Main); } return Main; })();
`})
	got := ""
	for _, u := range in.TypeScript["a.ts"].Routes.Uses {
		got += u.Name
		if u.Member != "" {
			got += "." + u.Member
		}
		if u.Conditional > 0 {
			got += "?"
		}
		got += " "
	}
	want := "Old2 Layer.mergeAll? Main Dev? Main? Dev? Kept Ns.route Ns.Base Main text Dev? all f? Main "
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
