package clients

import (
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

// valuePositions are the positions of the grammar a name V that holds a
// followed axios object can stand in, and what becomes of the value: "read"
// (no value goes on: a read, a binding of the name, a type), "escape", or
// the sinks as kind and name.
var valuePositions = []struct{ src, want string }{
	// JavaScript (`//js`).
	{"function g(V) {} //js", "read"},
	{"function g(x = V) {} //js", "name x"},
	{"class A { f = V; } //js", "prop f"},
	{"class A { #f = V; } //js", "escape"},
	{"const x = <A b={V} />; //js", "escape"},
	// Statements.
	{"V;", "read"},
	{"if (V) f();", "read"},
	{"while (V) f();", "read"},
	{"do { f(); } while (V);", "read"},
	{"for (V; ; ) f();", "read"},
	{"for (; V; V) f();", "read"},
	{"for (const x of V) f();", "escape"},
	{"for (const x in V) f();", "escape"},
	{"for (V of list) f();", "read"},
	{"for (const V of list) f();", "read"},
	{"switch (V) { case 1: }", "read"},
	{"switch (x) { case V: }", "read"},
	{"throw V;", "escape"},
	{"with (V) f();", "escape"},
	{"V: for (;;) break V;", "read"},
	{"V: for (;;) continue V;", "read"},
	{"try { f(); } catch (V) {}", "read"},
	{"function g() { return V; }", "factory g"},
	{"const g = () => { return V; };", "factory g"},
	{"const g = function () { return V; };", "factory g"},
	{"function* g() { return V; }", "escape"},
	{"function* g() { yield V; }", "escape"},
	{"list.map(() => { return V; });", "escape"},
	{"const o = { m() { return V; } };", "escape"},
	{"const o = { get m() { return V; } };", "escape"},
	{"class A { m() { return V; } }", "escape"},
	{"export default V;", "export"},
	{"export { V };", "read"},
	{"export { x as V };", "read"},
	{"export = V;", "escape"},
	{"import V from 'm';", "read"},
	{"import { V } from 'm';", "read"},
	{"import * as V from 'm';", "read"},
	{"import V = require('m');", "read"},
	{"import x = V.y;", "escape"},
	{"using x = V;", "name x"},
	// Declarations and patterns.
	{"const x = V;", "name x"},
	{"const x: T = V;", "name x"},
	{"const V = 1;", "read"},
	{"const { x } = V;", "escape"},
	{"const [x] = V;", "escape"},
	{"const { V } = o;", "read"},
	{"const { a: V } = o;", "read"},
	{"const { a: V = 1 } = o;", "read"},
	{"const { a: x = V } = o;", "name x"},
	{"const { x = V } = o;", "name x"},
	{"const { [V]: x } = o;", "read"},
	{"const { ...V } = o;", "read"},
	{"const [V] = l;", "read"},
	{"const [x = V] = l;", "name x"},
	{"const { a: { b } = V } = o;", "escape"},
	{"function V() {}", "read"},
	{"function* V() {}", "read"},
	{"const g = function V() {};", "read"},
	{"const g = function* V() {};", "read"},
	{"class V {}", "read"},
	{"const g = class V {};", "read"},
	{"enum V { a }", "read"},
	{"enum E { a = V }", "escape"},
	{"namespace V {}", "read"},
	{"function g(V) {}", "read"},
	{"function g(x = V) {}", "name x"},
	{"function g({ x } = V) {}", "escape"},
	{"function g(...V) {}", "read"},
	{"function g(V?: T) {}", "read"},
	{"export * as V from 'm';", "read"},
	{"const g = V => 1;", "read"},
	{"const g = (V) => 1;", "read"},
	{"class A { constructor(private V: T) {} }", "read"},
	// Expressions.
	{"x = V;", "name x"},
	{"x ??= V;", "name x"},
	{"x += V;", "read"},
	{"V = x;", "read"},
	{"V ||= x;", "read"},
	{"V++;", "read"},
	{"a.b = V;", "prop b"},
	{"a.b.c = V;", "prop c"},
	{"a[b] = V;", "escape"},
	{"a.#b = V;", "escape"},
	{"module.exports = V;", "escape"},
	{"[x] = V;", "escape"},
	{"({ x } = V);", "escape"},
	{"[V] = [1];", "read"},
	{"({ a: V } = o);", "read"},
	{"const x = y = V;", "name x name y"},
	{"const x = on ? V : y;", "name x"},
	{"const x = on ? y : V;", "name x"},
	{"const x = V ? 1 : 2;", "read"},
	{"const x = V || y;", "name x"},
	{"const x = y ?? V;", "name x"},
	{"const x = y && V;", "name x"},
	{"const x = V && y;", "read"},
	{"const x = V === y;", "read"},
	{"const x = 'a' in V;", "read"},
	{"const x = V instanceof A;", "read"},
	{"const x = (f(), V);", "name x"},
	{"const x = (V, y);", "read"},
	{"const x = (V);", "name x"},
	{"const x = V as T;", "name x"},
	{"const x = V satisfies T;", "name x"},
	{"const x = V!;", "name x"},
	{"const x = !V;", "read"},
	{"const x = typeof V;", "read"},
	{"void V;", "read"},
	{"async function g() { const x = await V; }", "name x"},
	{"const g = () => V;", "factory g"},
	{"const g = async () => V;", "factory g"},
	{"const g = () => () => V;", "escape"},
	{"(() => V)();", "read"},
	{"const x = (() => V)();", "name x"},
	{"run(() => V);", "escape"},
	{"const x = `${V}`;", "read"},
	{"const x = tag`${V}`;", "escape"},
	{"V();", "read"},
	{"new V();", "escape"},
	{"f(V);", "arg f 0"},
	{"f(1, V);", "arg f 1"},
	{"f(a as Map<A, B>, V as Map<A, B>);", "arg f 1"},
	{"n.f(V);", "arg n.f 0"},
	{"a.b.f(V);", "escape"},
	{"f?.(V);", "arg f 0"},
	{"n?.f(V);", "escape"},
	{"(on ? f : g)(V);", "escape"},
	{"f(...V);", "escape"},
	{"f(...l, V);", "escape"},
	{"new K(V);", "escape"},
	{"super(V);", "escape"},
	{"import(V);", "escape"},
	{"f<T>(V);", "arg f 0"},
	{"const x = [V];", "escape"},
	{"const x = [...V];", "escape"},
	{"f([V]);", "escape"},
	{"for (const x of [V]) { f(); }", "escape"},
	{"if (f([V])) { g(); }", "escape"},
	{"const x = on ? f(V) : {};", "arg f 0"},
	{"const x = { V };", "holder x.V"},
	{"const x = { a: V };", "holder x.a"},
	{"x = { a: V };", "holder x.a"},
	{"const x = { 'a': V };", "escape"},
	{"const x = { [k]: V };", "escape"},
	{"const x = { [V]: 1 };", "read"},
	{"const x = { ...V };", "escape"},
	{"const x = { a: { b: V } };", "escape"},
	{"const x = { a: V, m() { this.a; } };", "escape"},
	{"const x = { a: V, m() { return 1; } };", "holder x.a"},
	{"f({ a: V });", "arg f 0 a"},
	{"new K({ a: V });", "escape"},
	{"g = () => ({ V });", "escape"},
	{"export default { V };", "escape"},
	{"a.b = { V };", "escape"},
	{"const x = { V() {} };", "read"},
	{"const x = { V: 1 };", "read"},
	{"a.V;", "read"},
	{"a[V];", "read"},
	{"a?.[V];", "read"},
	{"V[0];", "escape"},
	{"V.get('x');", "read"},
	{"V.get<T>('x');", "read"},
	{"V.get;", "read"},
	{"V.get = f;", "escape"},
	{"V.get ??= f;", "escape"},
	{"delete V.get;", "escape"},
	{"(V as any).get = f;", "escape"},
	{"[V.get] = [f];", "escape"},
	{"({ a: V.get } = o);", "escape"},
	{"for (V.get of l) f();", "escape"},
	{"V.other;", "escape"},
	{"V.#get;", "escape"},
	{"V.defaults;", "site"},
	{"V?.interceptors;", "site"},
	{"const x = V.create();", "name x"},
	{"const x = V.create;", "escape"},
	{"const x = V.default;", "name x"},
	{"const g = f<typeof V>;", "read"},
	// Classes.
	{"class A { f = V; }", "prop f"},
	{"class A { static f = V; }", "prop f"},
	{"class A { #f = V; }", "escape"},
	{"class A { V = 1; }", "read"},
	{"class A { V() {} }", "read"},
	{"class A { [V] = 1; }", "read"},
	{"class A { static { f(V); } }", "arg f 0"},
	{"class A extends V {}", "escape"},
	{"class A extends f(V) {}", "arg f 0"},
	{"abstract class V {}", "read"},
	{"@V class A {}", "escape"},
	{"@f(V) class A {}", "arg f 0"},
	// JSX.
	{"const x = <A b={V} />;", "escape"},
	{"const x = <A>{V}</A>;", "escape"},
	{"const x = <A {...V} />;", "escape"},
	{"const x = <V />;", "escape"},
	{"const x = <V>a</V>;", "escape"},
	{"const x = <V.B />;", "escape"},
	{"const x = <A V=\"1\" />;", "read"},
	{"const x = <A>V</A>;", "read"},
	// Types.
	{"type T = typeof V;", "read"},
	{"type T = V.U;", "read"},
	{"type T = V;", "read"},
	{"function g(x): x is V { return true; }", "read"},
	{"interface I { V: string; m(V: string): void; }", "read"},
	{"type T = { [V: string]: 1 };", "read"},
	{"type F = (V: string) => void;", "read"},
	{"declare const V: string;", "read"},
	{"declare function V(): void;", "read"},
}

// valuelessKinds are the node kinds no identifier that stands for a value
// is a direct child of: containers whose children are statements or other
// nodes, leaves, and types.
var valuelessKinds = strings.Fields(`abstract_method_signature accessibility_modifier adding_type_annotation ambient_declaration array_type asserts asserts_annotation
	call_signature class_body class_static_block comment conditional_type constraint construct_signature constructor_type debugger_statement declaration default_type else_clause empty_statement
	enum_body escape_sequence existential_type export_clause expression extends_type_clause false finally_clause flow_maybe_type function_signature function_type generic_type hash_bang_line
	html_character_reference html_comment identifier implements_clause import import_attribute import_statement index_type_query infer_type interface_body interface_declaration intersection_type
	jsx_attribute jsx_element jsx_namespace_name jsx_text lexical_declaration literal_type lookup_type mapped_type_clause meta_property method_definition method_signature named_imports null number
	nested_type_identifier object_type omitting_type_annotation opting_type_annotation optional_chain optional_type override_modifier parenthesized_type pattern predefined_type primary_expression primary_type
	private_property_identifier program property_identifier property_signature readonly_type regex regex_flags regex_pattern rest_type satisfies_expression shorthand_property_identifier
	shorthand_property_identifier_pattern statement statement_block statement_identifier string string_fragment super switch_body switch_default template_literal_type template_string template_type this
	this_type true try_statement tuple_type type type_alias_declaration type_annotation type_arguments type_identifier type_parameter type_parameters type_predicate_annotation undefined union_type
	variable_declaration object instantiation_expression using_declaration export_statement jsx_closing_element import_alias import_require_clause labeled_statement break_statement continue_statement
	class_declaration abstract_class_declaration type_assertion class_heritage extends_clause type_predicate index_signature module internal_module`)

// TestValuePositions checks where the syntax tree says a value goes, over a
// table of the grammar's positions, and that every node kind of the grammar
// is a position of the table or a kind that holds no value.
func TestValuePositions(t *testing.T) {
	seen := map[string]bool{}
	for _, kind := range valuelessKinds {
		seen[kind] = true
	}
	inTable := map[string]bool{}
	for _, tc := range valuePositions {
		file := "a.ts"
		if strings.HasSuffix(tc.src, "//js") {
			file = "a.js"
		} else if strings.Contains(tc.src, "<A") || strings.Contains(tc.src, "<V") {
			file = "a.tsx"
		}
		tree := readSyntax(nil, file, tc.src, newCodeText(maskCode(tc.src)))
		if tree == nil {
			t.Fatalf("%s: not parsed", tc.src)
		}
		var got []string
		for _, at := range nameOccurrences(tc.src, "V") {
			if n := tree.names[at[0]]; n != nil && tree.parents[n] != nil {
				p := tree.parents[n]
				inTable[p.Kind] = true
				if g := tree.parents[p]; g != nil && p.Kind == "parenthesized_expression" {
					inTable[g.Kind] = true
				}
			}
			for _, s := range tree.nameSinks(at[0], false, false, nil) {
				text := string(s.kind)
				switch s.kind {
				case sinkName, sinkFactory, sinkProp:
					text += " " + s.name
				case sinkHolder:
					text += " " + s.name + "." + s.prop
				case sinkArg:
					text = strings.TrimSpace(text + " " + s.name + " " + string(rune('0'+s.index)) + " " + s.prop)
				}
				got = append(got, text)
			}
		}
		sort.Strings(got)
		if len(got) == 0 {
			got = []string{"read"}
		}
		// Several escapes of one position count once.
		out := got[:1]
		for _, g := range got[1:] {
			if g != out[len(out)-1] {
				out = append(out, g)
			}
		}
		if text := strings.Join(out, " "); text != tc.want {
			t.Errorf("%s: %s, want %s", tc.src, text, tc.want)
		}
	}
	for kind := range typescript.EntryGrammar {
		if !seen[kind] && !inTable[kind] {
			t.Errorf("the grammar's kind %s is no position of the table", kind)
		}
	}
	for kind := range inTable {
		if _, ok := typescript.EntryGrammar[kind]; !ok && kind != "ERROR" {
			t.Errorf("%s is no kind of the grammar", kind)
		}
	}
	// A kind the reading does not know is an escape.
	c := &climber{t: &syntax{code: newCodeText(""), parents: map[*parse.Node]*parse.Node{}}}
	child := &parse.Node{Kind: "identifier", Text: "V"}
	c.t.parents[child] = &parse.Node{Kind: "a_new_kind", Children: []*parse.Node{child}}
	if c.climb(child, false); len(c.out) != 1 || c.out[0].kind != sinkEscape {
		t.Errorf("an unknown kind gives %v", c.out)
	}
}
