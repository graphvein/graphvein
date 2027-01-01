package secretmask

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/secretclass"
)

// Records masks the credentials in one repository's records. Its rules are
// secretclass's; what it adds is what only the whole repository tells: the
// path segments that stand in a route, which stay, and the new identities
// of the nodes whose name held a secret.
type Records struct {
	// keep are the path segments of the repository's routes.
	keep map[string]bool
	// short are the short tokens in the addresses of environment values,
	// masked wherever a record repeats such an address.
	short map[string]bool
	// renamed maps an identity to its masked one; taken are the
	// identities in use.
	renamed map[string]string
	taken   map[string]bool
}

// NewRecords returns the masker of the repository whose nodes are given.
// Two nodes whose identities differ only in a masked part keep two
// identities: the later one takes the suffix "@2", "@3" and so on, as two
// calls of the same text in one function do. An identity without a secret
// never changes.
func NewRecords(nodes []contract.Node) *Records {
	r := &Records{keep: map[string]bool{}, short: map[string]bool{}, renamed: map[string]string{}, taken: make(map[string]bool, len(nodes))}
	for _, n := range nodes {
		if n.Kind == "file" || n.File != "" && n.File != "." {
			// A folder of the repository is no secret of its texts.
			r.keepSegments("/" + n.File)
		}
		if !routeKinds[n.Kind] {
			continue
		}
		r.keepSegments(n.Name)
		for key, value := range n.Attributes {
			if !strings.Contains(key, "path") {
				continue
			}
			for _, template := range templates(value) {
				r.keepSegments(template)
			}
		}
	}
	for _, n := range nodes {
		if environmentKinds[n.Kind] {
			r.shortTokens(n.Attributes)
		}
	}
	var changed []contract.Node
	for _, n := range nodes {
		if _, ok := r.maskedIdentity(n.Identity); ok {
			changed = append(changed, n)
		} else {
			r.taken[n.Identity] = true
		}
	}
	sort.SliceStable(changed, func(i, j int) bool { return before(changed[i], changed[j]) })
	for _, n := range changed {
		r.Rename(n.Identity)
	}
	return r
}

// environmentKinds are the nodes that hold environment values.
var environmentKinds = map[string]bool{"compose_identity": true, "folder_environment": true, "kubernetes_workload": true}

// addressPath is the path of a stored environment value, as the identity
// pass encodes one: {"host":"h","kind":"url","path":"/x"}.
var addressPath = regexp.MustCompile(`"kind":"url","path":("(?:[^"\\]|\\.)*")`)

// shortTokens collects the short tokens of a node's environment values.
func (r *Records) shortTokens(attributes map[string]any) {
	data, err := json.Marshal(attributes)
	if err != nil {
		return
	}
	for _, m := range addressPath.FindAllSubmatch(data, -1) {
		var path string
		if json.Unmarshal(m[1], &path) != nil {
			continue
		}
		for _, segment := range strings.Split(path, "/") {
			if secretclass.ShortToken(segment) && !r.keep[segment] {
				r.short[segment] = true
			}
		}
	}
}

// before orders nodes by their place in the source, so that which of two
// equal texts takes the ordinal never depends on the masked value.
func before(a, b contract.Node) bool {
	if a.File != b.File {
		return a.File < b.File
	}
	if a.Span == nil || b.Span == nil || *a.Span == *b.Span {
		return a.Span == nil && b.Span != nil
	}
	if a.Span.StartLine != b.Span.StartLine {
		return a.Span.StartLine < b.Span.StartLine
	}
	if a.Span.StartColumn != b.Span.StartColumn {
		return a.Span.StartColumn < b.Span.StartColumn
	}
	return a.Span.EndLine < b.Span.EndLine || a.Span.EndLine == b.Span.EndLine && a.Span.EndColumn < b.Span.EndColumn
}

// templates are the "template" texts of a route's path entries, typed as a
// linker made them or as a store decoded them.
func templates(paths any) []string {
	data, err := json.Marshal(paths)
	if err != nil {
		return nil
	}
	var entries []struct {
		Template *string `json:"template"`
	}
	if json.Unmarshal(data, &entries) != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.Template != nil {
			out = append(out, *e.Template)
		}
	}
	return out
}

// routeKinds are the nodes whose paths are a repository's route table.
var routeKinds = map[string]bool{"route": true, "api_operation": true, "ui_route": true}

func (r *Records) keepSegments(text string) {
	secretclass.PathTokens(text, func(start, end int) { r.keep[text[start:end]] = true })
	secretclass.MaskSegments(text, func(segment string) bool {
		if secretclass.ShortToken(segment) {
			r.keep[segment] = true
		}
		return false
	})
}

// Text masks a text that stands in a record.
func (r *Records) Text(s string) string {
	return r.mask(s, absolutePath(s), false)
}

// absolutePath reports a text with a URL or a path that starts with "/" in
// it; "a/b" is a file of the repository or a package.
func absolutePath(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '/' && (i == 0 || strings.IndexByte(" :\"'`(=/", s[i-1]) >= 0) {
			return true
		}
	}
	return false
}

// mask applies the rules to a text, and the identity rule to the
// identities inside it: an identity is no URL, though it looks like one.
func (r *Records) mask(s string, paths, calls bool) string {
	plain := func(s string) string {
		if calls {
			s = secretclass.MaskCalls(s)
		}
		s = secretclass.MaskTokens(secretclass.MaskURLText(secretclass.MaskPair(s)))
		if paths {
			s = secretclass.MaskPathTokens(s, r.keep)
			if len(r.short) > 0 {
				s = secretclass.MaskSegments(s, func(segment string) bool { return r.short[segment] })
			}
		}
		return s
	}
	if !strings.Contains(s, "#") {
		return plain(s)
	}
	var b strings.Builder
	last := 0
	for _, m := range identityText.FindAllStringIndex(s, -1) {
		if _, _, _, err := contract.ParseIdentity(s[m[0]:m[1]]); err != nil {
			continue
		}
		b.WriteString(plain(s[last:m[0]]))
		b.WriteString(r.Identity(s[m[0]:m[1]]))
		last = m[1]
	}
	if last == 0 {
		return plain(s)
	}
	b.WriteString(plain(s[last:]))
	return b.String()
}

// identityText finds what may be an identity inside a text.
var identityText = regexp.MustCompile("[a-z][a-z0-9_]*:[A-Za-z0-9%._~/-]*#[A-Za-z0-9%._~-]+")

// callText masks the text of a call: every path in it is a URL's.
func (r *Records) callText(s string) string {
	return r.mask(s, true, false)
}

// ordinal is the suffix that tells calls of the same text apart.
var ordinal = regexp.MustCompile(`@[0-9]+$`)

// maskedIdentity masks an identity's qualified name; ok is false when
// nothing in it is a secret. The ordinal of a changed identity is dropped:
// Rename gives it a new one.
func (r *Records) maskedIdentity(id string) (string, bool) {
	if !strings.Contains(id, "%") {
		return id, false
	}
	kind, file, qualified, err := contract.ParseIdentity(id)
	if err != nil || kind == "file" {
		return id, false
	}
	masked := r.callText(qualified)
	if masked == qualified {
		return id, false
	}
	out, err := contract.Identity(kind, file, ordinal.ReplaceAllString(masked, ""))
	if err != nil {
		return id, false
	}
	return out, true
}

// Rename returns the identity a node is stored under, choosing one the
// first time.
func (r *Records) Rename(id string) string {
	if to, ok := r.renamed[id]; ok {
		return to
	}
	masked, ok := r.maskedIdentity(id)
	if !ok {
		return id
	}
	to := masked
	for n := 2; r.taken[to]; n++ {
		to = fmt.Sprintf("%s%%40%d", masked, n)
	}
	r.taken[to], r.renamed[id] = true, to
	return to
}

// Identity is the stored form of an identity a record names.
func (r *Records) Identity(id string) string {
	if to, ok := r.renamed[id]; ok {
		return to
	}
	masked, _ := r.maskedIdentity(id)
	return masked
}

// Node masks a node's identity and names. Its attributes are masked when
// it is written (Line).
func (r *Records) Node(n contract.Node) contract.Node {
	to, ok := r.renamed[n.Identity]
	if !ok {
		return n
	}
	n.Identity = to
	n.Name = r.callText(n.Name)
	if _, _, qualified, err := contract.ParseIdentity(to); err == nil {
		n.QualifiedName = qualified
	}
	return n
}

// Edge masks the identities of an edge's ends.
func (r *Records) Edge(e contract.Edge) contract.Edge {
	if len(r.renamed) == 0 {
		return e
	}
	e.Source, e.Target = r.Identity(e.Source), r.Identity(e.Target)
	return e
}

// plainKeys are the members that hold no text of the code.
var plainKeys = map[string]bool{"type": true, "kind": true, "content_hash": true, "file": true, "files": true, "language": true}

// defaultKeys are the members that hold a value a parameter, option or
// column takes by itself.
var defaultKeys = map[string]bool{"default": true, "default_value": true, "server_default": true, "server_default_text": true}

// Line masks every text of one encoded record or cached payload (JSON) and
// returns data itself when it holds no secret.
func (r *Records) Line(data []byte) []byte {
	if bytes.HasPrefix(data, []byte(`{"type":"file",`)) {
		return data
	}
	w := lineMasker{r: r, message: bytes.HasPrefix(data, []byte(`{"type":"diagnostic",`)), files: bytes.Contains(data, []byte(`"kind":"file"`)), in: data, defaults: bytes.Contains(data, []byte(`default`)),
		call: bytes.Contains(data, []byte(`"client_call"`)), route: bytes.Contains(data, []byte(`"kind":"route"`))}
	w.value(0, "", "")
	if w.last == 0 {
		return data
	}
	w.out.Write(data[w.last:])
	return w.out.Bytes()
}

// lineMasker walks valid JSON and copies it with the texts masked; what
// stays is copied byte for byte.
type lineMasker struct {
	r              *Records
	in             []byte
	out            bytes.Buffer
	last           int
	defaults, call bool
	// files says that a file's node may stand in the data; file is set for
	// the members of that node alone: its names are its path. Any other object
	// that names a file ({"kind":"file","written":...}) hides nothing. message
	// marks a diagnostic, whose text quotes calls.
	files, file, message bool
	// calls is set inside a member that lists middleware or holds the login
	// check, and in a route for the members that repeat its text. route marks
	// data with a route in it: it only ever masks more, so it is not limited
	// to the route's own node.
	route bool
	calls bool
	// address is set inside the value of an environment variable that is a
	// URL.
	address bool
}

func (w *lineMasker) space(i int) int {
	for i < len(w.in) && (w.in[i] == ' ' || w.in[i] == '\n' || w.in[i] == '\t' || w.in[i] == '\r') {
		i++
	}
	return i
}

// stringEnd is the offset after the string that starts at i.
func (w *lineMasker) stringEnd(i int) int {
	for i++; i < len(w.in); i++ {
		switch w.in[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(w.in)
}

// value walks the value at i, the member key of an object named name (the
// nearest "name" around it), and returns the offset after it.
func (w *lineMasker) value(i int, key, name string) int {
	i = w.space(i)
	if i >= len(w.in) {
		return i
	}
	switch w.in[i] {
	case '{':
		if w.defaults {
			if own := w.name(i); own != "" {
				name = own
			}
		}
		file := w.files && w.fileNode(i)
		for i = w.space(i + 1); i < len(w.in) && w.in[i] != '}'; {
			if w.in[i] == ',' {
				i = w.space(i + 1)
				continue
			}
			end := w.stringEnd(i)
			member := string(w.in[i+1 : max(i+1, end-1)])
			w.file = false
			w.text(i, end, "", "")
			i = w.space(end)
			if i < len(w.in) && w.in[i] == ':' {
				i++
			}
			outer, address := w.calls, w.address
			w.calls = outer || strings.Contains(member, "middleware") || member == "login_check" || member == "login_check_by_path" || w.route && (member == "function" || member == "expression" || member == "reason" || member == "detail")
			if member == "value" {
				w.address = urlValue.Match(w.in[w.space(i):])
			}
			w.file = file
			next := w.value(i, member, name)
			w.calls, w.address = outer, address
			if next <= i {
				return len(w.in)
			}
			i = w.space(next)
		}
		return i + 1
	case '[':
		for i = w.space(i + 1); i < len(w.in) && w.in[i] != ']'; {
			if w.in[i] == ',' {
				i = w.space(i + 1)
				continue
			}
			next := w.value(i, key, name)
			if next <= i {
				return len(w.in)
			}
			i = w.space(next)
		}
		return i + 1
	case '"':
		end := w.stringEnd(i)
		w.text(i, end, key, name)
		return end
	}
	for i < len(w.in) && !bytes.ContainsRune([]byte(",]} \n\t\r"), rune(w.in[i])) {
		i++
	}
	return i
}

// urlValue is the beginning of an environment value that is a URL.
var urlValue = regexp.MustCompile(`^\{"host":"(?:[^"\\]|\\.)*","kind":"url"`)

// fileNode says whether the object at i is the node of a file: both its own
// kind and its identity say so.
func (w *lineMasker) fileNode(i int) bool {
	var o struct {
		Kind     any `json:"kind"`
		Identity any `json:"identity"`
	}
	if json.NewDecoder(bytes.NewReader(w.in[i:])).Decode(&o) != nil {
		return false
	}
	id, _ := o.Identity.(string)
	return o.Kind == "file" && strings.HasPrefix(id, "file:")
}

// name reads the "name" member of the object at i, its last part for a
// dotted one.
func (w *lineMasker) name(i int) string {
	var o struct {
		Name any `json:"name"`
	}
	if json.NewDecoder(bytes.NewReader(w.in[i:])).Decode(&o) != nil {
		return ""
	}
	s, _ := o.Name.(string)
	if k := strings.LastIndexByte(s, '.'); k >= 0 {
		s = s[k+1:]
	}
	return s
}

// text masks the string literal in[i:end].
func (w *lineMasker) text(i, end int, key, name string) {
	raw := w.in[i:end]
	secretDefault := w.defaults && defaultKeys[key] && name != ""
	if len(raw) < 6 || plainKeys[key] || w.file && (key == "identity" || key == "name" || key == "qualified_name") || !secretDefault && !suspect(raw[1:len(raw)-1]) {
		return
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return
	}
	masked := s
	switch {
	case w.r.renamed[s] != "":
		masked = w.r.renamed[s]
	case w.message || w.calls:
		masked = w.r.mask(s, absolutePath(s), true)
	case w.call:
		masked = w.r.callText(s)
	default:
		masked = w.r.Text(s)
	}
	if w.address && key == "path" {
		masked = secretclass.MaskSegments(masked, func(segment string) bool { return secretclass.ShortToken(segment) && !w.r.keep[segment] })
	}
	if secretDefault && (key != "default" || strings.Contains(masked, "'")) {
		// A model column's "default" names a kind of default; a
		// migration's holds the SQL expression.
		masked = secretclass.MaskDefault(name, masked)
	}
	if masked == s {
		return
	}
	encoded, err := json.Marshal(masked)
	if err != nil {
		return
	}
	w.out.Write(w.in[w.last:i])
	w.out.Write(encoded)
	w.last = end
}

// suspect reports a string that may hold something to mask, without
// decoding it.
func suspect(raw []byte) bool {
	if bytes.Contains(raw, []byte("/services/T")) || bytes.Contains(raw, []byte("/webhooks/")) {
		return true
	}
	run := 0
	for _, c := range raw {
		switch {
		case c == '@' || c == '=' || c == '%' || c == '\'' || c == '"' || c == '`' || c == '$':
			return true
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' || c == ':' || c == '+':
			if run++; run >= 16 {
				return true
			}
		default:
			run = 0
		}
	}
	return false
}
