package java

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/besteffort"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// argumentNames are the annotations besides the mapping ones whose
// arguments are kept: the packages an application scans and the property
// files it adds.
var argumentNames = map[string]bool{"SpringBootApplication": true, "ComponentScan": true, "PropertySource": true,
	// What a request or response holds (docs/contract/claims/route-shape-spring.md).
	"RequestParam": true, "PathVariable": true, "RequestHeader": true, "CookieValue": true, "RequestPart": true, "RequestBody": true, "ModelAttribute": true, "ResponseStatus": true,
	"JsonProperty": true, "JsonIgnore": true, "JsonIgnoreProperties": true, "JsonInclude": true, "JsonFormat": true, "JsonGetter": true, "JsonSetter": true,
	"Getter": true, "Setter": true, "Accessors": true,
	// Who may call a route (docs/contract/claims/login-checks.md).
	"PreAuthorize": true, "Secured": true, "RolesAllowed": true, "Order": true, "Profile": true, "EnableMethodSecurity": true, "EnableGlobalMethodSecurity": true,
	"Component": true, "Service": true, "Repository": true, "Configuration": true,
	"Min": true, "Max": true, "DecimalMin": true, "DecimalMax": true, "Size": true, "Length": true, "Range": true, "Pattern": true, "Digits": true}

// constantTypes are the field types a constant that is part of a path can
// have (JLS 15.29), floating-point ones left out.
var constantTypes = map[string]bool{"String": true, "java.lang.String": true, "int": true, "short": true, "byte": true, "long": true, "char": true, "boolean": true}

// writtenSettings are the settings, in canonical spelling, that a string
// literal of the code is a hook for: Spring Boot's path prefixes, and what
// chooses the configuration files and profiles.
var writtenSettings = []string{"server.servlet.contextpath", "server.contextpath", "spring.mvc.servlet.path", "server.servletpath", "spring.webflux.basepath",
	"spring.config.name", "spring.config.location", "spring.config.additionallocation", "spring.config.import",
	"spring.profiles.active", "spring.profiles.default", "spring.profiles.include", "spring.application.json"}

// mappingNames are the simple names of Spring's request mapping
// annotations.
var mappingNames = map[string]bool{"RequestMapping": true, "GetMapping": true, "PostMapping": true, "PutMapping": true, "DeleteMapping": true, "PatchMapping": true}

// plainAnnotations are annotations of java.lang that say nothing about a
// route; a method with no other annotation is not kept.
var plainAnnotations = map[string]bool{"Override": true, "Deprecated": true, "SuppressWarnings": true, "SafeVarargs": true, "FunctionalInterface": true}

// springHooks are the methods whose call or declaration changes the paths
// or the slash matching of every controller (rows SM-P5 and SM-L2 of
// docs/contract/claims/spring-mvc.md).
var springHooks = map[string]bool{"addPathPrefix": true, "setPathPrefixes": true, "getMappingForMethod": true, "setUseTrailingSlashMatch": true,
	"setContextPath": true, "setMatchOptionalTrailingSeparator": true, "setUseSuffixPatternMatch": true, "setUrlPathHelper": true, "setPathMatcher": true, "setPatternParser": true}

// objectMethods are the java.lang.Object methods a class overrides without
// saying anything about its other supertypes.
var objectMethods = map[string]bool{"equals": true, "hashCode": true, "toString": true, "clone": true, "finalize": true}

// springFacts reads the route payload of a file (ADR 0118): syntax only.
// identities maps a declaration's syntax node to its emitted node.
func springFacts(source []byte, root *parse.Node, identities map[*parse.Node]string) *facts.JavaFacts {
	out := &facts.JavaFacts{Version: facts.JavaVersion}
	r := &springReader{source: source, identities: identities}
	for _, c := range root.Children {
		r.typeDeclaration(c, "", false, out)
	}
	r.findHooks(root, false)
	out.Hooks, out.Security = r.hooks, r.security
	return out
}

type springReader struct {
	source     []byte
	identities map[*parse.Node]string
	hooks      []facts.JavaHook
	security   []facts.JavaSecurity
}

func (r *springReader) hook(name, value string, n *parse.Node) {
	r.hooks = append(r.hooks, facts.JavaHook{Name: name, Value: value, Line: facts.Span(n).StartLine})
}

// findHooks reads every place of a file that changes controller paths or
// writes a setting. reading is set below a call that reads settings.
func (r *springReader) findHooks(n *parse.Node, reading bool) {
	switch n.Kind {
	case "annotation", "marker_annotation":
		return // @Value and its relatives read; @PropertySource has a rule
	case "method_declaration":
		if name := facts.Text(n.Fields["name"]); springHooks[name] {
			r.hook(name, "", n)
		}
	case "method_invocation":
		name := facts.Text(n.Fields["name"])
		if springHooks[name] {
			r.hook(name, "", n)
		}
		if args := n.Fields["arguments"]; args != nil && (name == "setAdditionalProfiles" || name == "profiles") {
			value := ""
			for i, a := range args.Children {
				text, ok := javaString(a.Text)
				if a.Kind != "string_literal" || !ok {
					text = "?"
				}
				if i > 0 {
					value += ","
				}
				value += text
			}
			r.hook("profiles", value, n)
		}
		if object := n.Fields["object"]; object != nil {
			r.findHooks(object, reading)
		}
		if args := n.Fields["arguments"]; args != nil {
			r.findHooks(args, readsSetting(name))
		}
		return
	case "object_creation_expression":
		name := facts.Text(n.Fields["type"])
		args := n.Fields["arguments"]
		if strings.HasPrefix(name, "DispatcherServletRegistrationBean") || strings.HasSuffix(name, "ServletWebServerFactory") && args != nil && len(args.Children) > 1 {
			r.hook(name, "", n)
		}
	case "superclass":
		if strings.HasSuffix(strings.TrimSpace(n.Text), "ServletWebServerFactory") {
			r.hook(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(n.Text), "extends")), "", n)
		}
	case "string_literal":
		if !reading {
			r.setting(n)
		}
		return
	}
	for i, c := range n.Children {
		if n.Kind == "argument_list" && c.Kind == "string_literal" && !reading {
			// setProperty(name, value) and map entries: the value stands
			// beside the name.
			before := len(r.hooks)
			r.setting(c)
			if len(r.hooks) > before && r.hooks[before].Value == "" && i+1 < len(n.Children) && n.Children[i+1].Kind == "string_literal" {
				r.hooks[before].Value, _ = javaString(n.Children[i+1].Text)
			}
			continue
		}
		r.findHooks(c, reading)
	}
}

// readsSetting reports the names of methods that read a setting rather than
// write it (Environment.getProperty and its relatives).
func readsSetting(name string) bool {
	for _, prefix := range []string{"get", "contains", "require", "has", "is", "equals", "log", "info", "debug", "warn", "error"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// setting records a string literal that starts with the name of a setting,
// alone or as a command-line argument with its value.
func (r *springReader) setting(n *parse.Node) {
	text, ok := javaString(n.Text)
	if !ok {
		return
	}
	text = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(text), "--"), "-D")
	name, value := text, ""
	if i := strings.IndexAny(text, "=: "); i >= 0 {
		name, value = text[:i], strings.TrimSpace(text[i+1:])
	}
	canonical := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(name))
	for _, s := range writtenSettings {
		if canonical == s {
			r.hook("property "+name, value, n)
		}
	}
}

func modifiers(n *parse.Node) *parse.Node {
	for _, c := range n.Children {
		if c.Kind == "modifiers" {
			return c
		}
	}
	return nil
}

func hasModifier(m *parse.Node, word string) bool {
	if m == nil {
		return false
	}
	for _, t := range m.Tokens {
		if t == word {
			return true
		}
	}
	return false
}

// typeDeclaration reads one type and its member types. inInterface says
// the enclosing type makes its member types static.
func (r *springReader) typeDeclaration(n *parse.Node, owner string, inInterface bool, out *facts.JavaFacts) {
	tk, ok := typeKinds[n.Kind]
	name := facts.Text(n.Fields["name"])
	if !ok || name == "" {
		return
	}
	m := modifiers(n)
	t := facts.JavaType{Path: facts.Join(owner, name), Kind: tk[0], Node: r.identities[n], Abstract: hasModifier(m, "abstract"), Span: facts.Span(n.Fields["name"])}
	t.Inner = owner != "" && !inInterface && t.Kind == "class" && !hasModifier(m, "static")
	t.Annotations = r.annotations(m)
	r.shapeOfType(n, m, &t)
	for _, c := range n.Children {
		switch c.Kind {
		case "superclass", "super_interfaces", "extends_interfaces":
			r.supers(c, &t)
		}
	}
	at := len(out.Types)
	out.Types = append(out.Types, t)
	if body := n.Fields["body"]; body != nil {
		r.body(body, &t, out)
	}
	out.Types[at] = t
}

func (r *springReader) supers(n *parse.Node, t *facts.JavaType) {
	for _, c := range n.Children {
		if c.Kind == "type_list" {
			r.supers(c, t)
			continue
		}
		if name := r.typeName(c); name != "" {
			t.Supers = append(t.Supers, name)
		} else {
			t.Supers = append(t.Supers, "?")
		}
	}
}

// typeName is a type's name without type arguments and annotations; "" for
// a form that is not a class or interface type.
func (r *springReader) typeName(n *parse.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case "type_identifier", "identifier", "void_type", "integral_type", "boolean_type", "floating_point_type":
		return n.Text
	case "scoped_type_identifier", "scoped_identifier":
		text := besteffort.TypeText(r.source, n, n.Start, n.End)
		if strings.ContainsAny(text, "<@") {
			return ""
		}
		return text
	case "generic_type", "annotated_type":
		for _, c := range n.Children {
			if name := r.typeName(c); name != "" {
				return name
			}
		}
	}
	return ""
}

func (r *springReader) body(body *parse.Node, t *facts.JavaType, out *facts.JavaFacts) {
	isInterface := t.Kind == "interface" || t.Kind == "annotation"
	for _, c := range body.Children {
		r.member(c, t, isInterface)
		switch c.Kind {
		case "enum_body_declarations":
			r.body(c, t, out)
		case "field_declaration", "constant_declaration":
			m := modifiers(c)
			constant := isInterface || hasModifier(m, "static") && hasModifier(m, "final")
			str := facts.Text(c.Fields["type"])
			for _, d := range c.Children {
				if d.Kind != "variable_declarator" {
					continue
				}
				name := facts.Text(d.Fields["name"])
				value := d.Fields["value"]
				if constant && value != nil && d.Fields["dimensions"] == nil && (constantTypes[str] || str == "String[]") {
					t.Constants = append(t.Constants, facts.JavaConstant{Name: name, Type: strings.TrimPrefix(str, "java.lang."), Value: r.expr(value, 0)})
				} else if name != "" {
					t.Fields = append(t.Fields, name)
				}
			}
		case "method_declaration":
			r.method(c, t)
			r.configures(c, t)
		default:
			r.typeDeclaration(c, t.Path, isInterface, out)
		}
	}
}

func (r *springReader) method(n *parse.Node, t *facts.JavaType) {
	m := modifiers(n)
	list := r.annotations(m)
	name := facts.Text(n.Fields["name"])
	keep, override, mapping := false, false, false
	for _, a := range list {
		simple := a.Name[strings.LastIndexByte(a.Name, '.')+1:]
		keep = keep || !plainAnnotations[simple]
		override = override || simple == "Override"
		mapping = mapping || mappingNames[simple]
	}
	if override && !mapping && !objectMethods[name] {
		t.Overrides++
	}
	parameters := r.parameters(n.Fields["parameters"])
	bound := false
	for _, p := range parameters {
		bound = bound || len(p.Annotations) > 0
	}
	if !keep && !bound || name == "" {
		return
	}
	out := facts.JavaMethod{Name: name, Node: r.identities[n], Static: hasModifier(m, "static"), Annotations: list, Returns: r.typeName(n.Fields["type"]), ReturnArg: r.typeArgument(n.Fields["type"])}
	for _, word := range []string{"static", "private", "final"} {
		if out.Closed == "" && hasModifier(m, word) {
			out.Closed = word
		}
	}
	if n.Fields["dimensions"] != nil || n.Fields["type"] != nil && n.Fields["type"].Kind == "array_type" {
		out.Returns, out.ReturnArg = "[]", ""
	}
	if list := n.Fields["parameters"]; list != nil {
		for _, p := range list.Children {
			if p.Kind != "formal_parameter" {
				continue
			}
			if name := r.typeName(p.Fields["type"]); name != "" {
				out.Params = append(out.Params, name)
			}
		}
	}
	if mapping || bound {
		r.handler(n, parameters, &out)
	}
	t.Methods = append(t.Methods, out)
}

// typeArgument is the name of a generic type's only type argument.
func (r *springReader) typeArgument(n *parse.Node) string {
	if n == nil || n.Kind != "generic_type" {
		return ""
	}
	for _, c := range n.Children {
		if c.Kind == "type_arguments" && len(c.Children) == 1 {
			return r.typeName(c.Children[0])
		}
	}
	return ""
}

func (r *springReader) annotations(m *parse.Node) []facts.JavaAnnotation {
	if m == nil {
		return nil
	}
	var out []facts.JavaAnnotation
	for _, c := range m.Children {
		if c.Kind != "marker_annotation" && c.Kind != "annotation" {
			continue
		}
		name := c.Fields["name"]
		if name == nil {
			continue
		}
		a := facts.JavaAnnotation{Name: besteffort.TypeText(r.source, name, name.Start, name.End), Span: facts.Span(c)}
		if simple := a.Name[strings.LastIndexByte(a.Name, '.')+1:]; mappingNames[simple] || argumentNames[simple] {
			if args := c.Fields["arguments"]; args != nil {
				for _, arg := range args.Children {
					switch {
					case arg.Kind == "element_value_pair":
						a.Args = append(a.Args, facts.JavaArgument{Name: facts.Text(arg.Fields["key"]), Value: r.expr(arg.Fields["value"], 0)})
					case strings.HasSuffix(arg.Kind, "comment"):
					default:
						a.Args = append(a.Args, facts.JavaArgument{Name: "value", Value: r.expr(arg, 0)})
					}
				}
			}
		}
		out = append(out, a)
	}
	return out
}

// maxExprDepth bounds how deep an expression is read; a deeper one is
// "other".
const maxExprDepth = 64

func (r *springReader) expr(n *parse.Node, depth int) facts.JavaExpr {
	if n == nil {
		return facts.JavaExpr{Kind: facts.JavaOther}
	}
	other := func() facts.JavaExpr {
		text := strings.Join(strings.Fields(n.Text), " ")
		if len(text) > 120 {
			cut := 117
			for cut > 0 && text[cut]&0xc0 == 0x80 {
				cut--
			}
			text = text[:cut] + "..."
		}
		return facts.JavaExpr{Kind: facts.JavaOther, Text: text}
	}
	if depth > maxExprDepth {
		return other()
	}
	children := func() []*parse.Node {
		var out []*parse.Node
		for _, c := range n.Children {
			if !strings.HasSuffix(c.Kind, "comment") {
				out = append(out, c)
			}
		}
		return out
	}
	switch n.Kind {
	case "string_literal":
		if v, ok := javaString(n.Text); ok {
			return facts.JavaExpr{Kind: facts.JavaString, Text: v}
		}
		if v, ok := textBlock(n.Text); ok {
			return facts.JavaExpr{Kind: facts.JavaString, Text: v}
		}
	case "decimal_integer_literal", "hex_integer_literal":
		digits := strings.ReplaceAll(strings.TrimRight(n.Text, "lL"), "_", "")
		if v, err := strconv.ParseInt(digits, 0, 32); err == nil && (digits == "0" || digits[0] != '0' || n.Kind == "hex_integer_literal") {
			return facts.JavaExpr{Kind: facts.JavaInt, Text: strconv.FormatInt(v, 10)}
		}
	case "character_literal":
		if len(n.Text) >= 3 {
			inner := n.Text[1 : len(n.Text)-1]
			if inner == `"` {
				return facts.JavaExpr{Kind: facts.JavaChar, Text: inner}
			}
			if v, ok := javaString(`"` + inner + `"`); ok {
				return facts.JavaExpr{Kind: facts.JavaChar, Text: v}
			}
		}
	case "true", "false":
		return facts.JavaExpr{Kind: facts.JavaBool, Text: n.Kind}
	case "ternary_expression":
		if c, a, b := n.Fields["condition"], n.Fields["consequence"], n.Fields["alternative"]; c != nil && a != nil && b != nil {
			return facts.JavaExpr{Kind: facts.JavaChoice, Items: []facts.JavaExpr{r.expr(c, depth+1), r.expr(a, depth+1), r.expr(b, depth+1)}}
		}
	case "identifier":
		return facts.JavaExpr{Kind: facts.JavaName, Text: n.Text}
	case "field_access":
		if name := dotted(n); name != "" {
			return facts.JavaExpr{Kind: facts.JavaName, Text: name}
		}
	case "parenthesized_expression":
		if list := children(); len(list) == 1 {
			return r.expr(list[0], depth+1)
		}
	case "array_creation_expression":
		if v := n.Fields["value"]; v != nil {
			return r.expr(v, depth+1)
		}
	case "binary_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		if left != nil && right != nil && facts.Text(n.Fields["operator"]) == "+" || left != nil && right != nil && len(n.Tokens) == 1 && n.Tokens[0] == "+" {
			items := []facts.JavaExpr{r.expr(left, depth+1), r.expr(right, depth+1)}
			if items[0].Kind == facts.JavaConcat {
				items = append(append([]facts.JavaExpr(nil), items[0].Items...), items[1])
			}
			return facts.JavaExpr{Kind: facts.JavaConcat, Items: items}
		}
	case "element_value_array_initializer", "array_initializer":
		out := facts.JavaExpr{Kind: facts.JavaArray}
		for _, c := range children() {
			out.Items = append(out.Items, r.expr(c, depth+1))
		}
		return out
	}
	return other()
}

// dotted is a field access made of names only, joined.
func dotted(n *parse.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case "identifier":
		return n.Text
	case "field_access":
		object, field := dotted(n.Fields["object"]), facts.Text(n.Fields["field"])
		if object != "" && field != "" && n.Fields["field"].Kind == "identifier" {
			return object + "." + field
		}
	}
	return ""
}

// textBlock is the value of a text block (JLS 3.10.6): the lines after the
// opening delimiter, their common indentation and trailing white space
// removed. A block with an escape is not read.
func textBlock(literal string) (string, bool) {
	if len(literal) < 7 || !strings.HasPrefix(literal, `"""`) || !strings.HasSuffix(literal, `"""`) || strings.Contains(literal, `\`) {
		return "", false
	}
	first, rest, ok := strings.Cut(strings.ReplaceAll(literal[3:len(literal)-3], "\r\n", "\n"), "\n")
	if !ok || strings.TrimSpace(first) != "" {
		return "", false
	}
	lines := strings.Split(rest, "\n")
	indent := -1
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t\f")
		if trimmed == "" && i != len(lines)-1 {
			continue
		}
		if n := len(line) - len(trimmed); indent < 0 || n < indent {
			indent = n
		}
	}
	for i, line := range lines {
		if len(line) < indent {
			line = ""
		} else {
			line = line[indent:]
		}
		lines[i] = strings.TrimRight(line, " \t\f")
	}
	return strings.Join(lines, "\n"), true
}

// javaString is the value of a string literal (JLS 3.10.5, 3.10.7); ok is
// false for a text block and for an escape it does not know.
func javaString(literal string) (string, bool) {
	if len(literal) < 2 || strings.HasPrefix(literal, `"""`) || literal[0] != '"' || literal[len(literal)-1] != '"' {
		return "", false
	}
	text := literal[1 : len(literal)-1]
	if !strings.Contains(text, `\`) {
		return text, true
	}
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			b.WriteByte(text[i])
			continue
		}
		i++
		if i >= len(text) {
			return "", false
		}
		switch text[i] {
		case 'b':
			b.WriteByte('\b')
		case 's':
			b.WriteByte(' ')
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'f':
			b.WriteByte('\f')
		case 'r':
			b.WriteByte('\r')
		case '"', '\'', '\\':
			b.WriteByte(text[i])
		case 'u':
			for i < len(text) && text[i] == 'u' {
				i++
			}
			if i+4 > len(text) {
				return "", false
			}
			v, err := strconv.ParseUint(text[i:i+4], 16, 16)
			if err != nil || v == '\\' || v == '"' || v >= 0xd800 && v < 0xe000 {
				return "", false
			}
			b.WriteRune(rune(v))
			i += 3
		default:
			return "", false
		}
	}
	return b.String(), true
}
