package clients

// An axios instance extended with extra members (rows AX-O-1, AX-O-R1,
// AX-O-R2 and AX-O-D of docs/extract/clients.md, "Wrapper objects, URL
// builders and document bases (T125)"):
//
//	const createApi = () => {
//		const api = axios.create({ baseURL: process.env.NEXT_PUBLIC_API_URL });
//		api.interceptors.request.use(async (config) => { ...headers...; return config; });
//		return Object.assign(api, { postStream });
//	};
//	export const api = createApi();
//
// Object.assign returns its first argument, so the result is the instance
// itself when the second argument cannot replace what a request reads.

// AssignedInstanceRows lists the rows of the extended instance table, in
// table order (TestClientRecallWave2Contract keeps it 1:1 with the table).
var AssignedInstanceRows = []string{"AX-O-1", "AX-O-R1", "AX-O-R2", "AX-O-D"}

// instanceMembers are the axios instance members a request reads or that
// change how it is sent; an extra object naming one refuses row AX-O-1.
var instanceMembers = map[string]bool{
	"request": true, "get": true, "delete": true, "head": true, "options": true, "post": true, "put": true, "patch": true,
	"postForm": true, "putForm": true, "patchForm": true, "getUri": true, "defaults": true, "interceptors": true, "create": true,
}

// assignedInstance applies row AX-O-1 to the call e: `Object.assign(I, X)`
// with the global Object, I resolving to an axios instance and X a plain
// object literal (no spread, method, accessor or computed key: the cached
// object keeps only pairs and shorthands, and its keys are checked) none of
// whose keys is an instance member; with no production interceptor or
// defaults write that may rewrite URLs (rows WO-R3, WO-R4 read as AX-O-R2).
func (r *resolver) assignedInstance(file string, scope int, e expr, depth int, seen map[string]bool) (object, bool) {
	callee := e.Object
	if callee == nil || callee.Kind != "member_expression" || callee.Name != "assign" || callee.Object == nil || callee.Object.Kind != "identifier" || callee.Object.Name != "Object" {
		return object{}, false
	}
	if _, _, shadowed := r.binding(file, scope, "Object"); shadowed {
		woTag("AX-O-D")
		return object{}, false
	}
	if len(e.Args) != 2 || e.Args[0].Kind != "identifier" && e.Args[0].Kind != "call_expression" {
		woTag("AX-O-D")
		return object{}, false
	}
	instance := r.resolve(file, scope, e.Args[0], depth, seen)
	if instance.kind != "axios" {
		woTag("AX-O-D")
		return object{}, false
	}
	extra := e.Args[1]
	if extra.Kind != "object" || extra.Invalid() || extra.Spread() || !plainObjectText(r.sources[file], extra) {
		woTag("AX-O-R1")
		return object{}, false
	}
	for key := range extra.Properties() {
		if instanceMembers[key] {
			woTag("AX-O-R1")
			return object{}, false
		}
	}
	if r.axiosRewritten(instance) {
		woTag("AX-O-R2")
		return object{}, false
	}
	woTag("AX-O-1")
	return instance, true
}

// axiosRewritten applies the axios audit (rows WO-R3 and WO-R4) to row
// AX-O-1: an occurrence that rewrites the instance's requests, or an
// admitted defaults.baseURL write.
func (r *resolver) axiosRewritten(instance object) bool {
	a := r.axiosReadingOf(instance)
	return a.refused || a.baseWrite
}

// plainObjectText checks the object literal's source text at its offset
// when the cached object does not say: a method, accessor or computed key
// leaves no property in the cached value, so the text must show only
// pairs and shorthands. Without the source (or offset) it refuses.
func plainObjectText(source []byte, e expr) bool {
	if e.Offset <= 0 || e.Offset >= len(source) || source[e.Offset] != '{' {
		return false
	}
	s := string(source)
	end, ok := matchingParen(s, e.Offset)
	if !ok {
		return false
	}
	text, ok := stripComments(s[e.Offset+1 : end])
	if !ok {
		return false
	}
	members := splitTopLevel(text)
	keys := 0
	for _, m := range members {
		m = trimSpace(m)
		if m == "" {
			continue
		}
		name := leadingName(m)
		rest := trimSpace(m[len(name):])
		if name == "" || name == "get" || name == "set" || name == "async" || rest != "" && rest[0] != ':' {
			return false
		}
		keys++
	}
	return keys == len(e.Properties())
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
