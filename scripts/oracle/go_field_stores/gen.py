#!/usr/bin/env python3
"""Generate Go programs that store routers in struct fields (rows GR-F1, GR-F2).

usage: gen.py OUT SEED COUNT

Each case is a package tree cases/cN of one Go module (OUT/src). A struct S
holds two routers R (prefix /a) and Q (prefix /b); a call reaches a store
that may give R the router of Q through some owner expression (OWNERS) and
some store form (STORES); then "/x" is registered on R. OUT/run holds the
same cases with the serving call replaced and a main package that asks the
real router which of /a/x and /b/x answers. OUT/cases.json lists the draw.
Own synthetic code only; the same seed gives the same programs.
"""
import json, os, random, sys

OUT, SEED, COUNT = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
rnd = random.Random(SEED)

ROUTERS = {
    # import, field type, root, subrouters (statements), registration
    "mux": ('"github.com/gorilla/mux"', "*mux.Router", "mux.NewRouter()",
            'a, b := root.PathPrefix("/a").Subrouter(), root.PathPrefix("/b").Subrouter()', 'HandleFunc("/x", hit)'),
    "chi": ('"github.com/go-chi/chi/v5"', "*chi.Mux", "chi.NewRouter()",
            'a, b := chi.NewRouter(), chi.NewRouter()\n\troot.Mount("/a", a)\n\troot.Mount("/b", b)', 'Get("/x", hit)'),
    "gin": ('"github.com/gin-gonic/gin"', "*gin.RouterGroup", "gin.New()",
            'a, b := root.Group("/a"), root.Group("/b")', 'GET("/x", gin.WrapF(hit))'),
}


class Case:
    def __init__(self, n):
        self.n = n
        self.fw = rnd.choice(["mux", "mux", "mux", "chi", "gin"])
        self.split = rnd.random() < 0.4   # S in package def, the store in package conf
        self.mode = rnd.choice(["one", "one", "two"])  # one write of R, or two owners (GR-F2)
        self.decls = []        # package level, beside the store
        self.defs = []         # package level, beside S
        self.body = []
        self.std = set()       # standard library imports of the store's file
        self.far = ""          # source of package farN
        self.S, self.R, self.Q = f"S{n}", f"R{n}", f"Q{n}"
        self.q = "def%d." % n if self.split else ""
        self.rt = ROUTERS[self.fw][1]
        self.fields = f"{self.R}, {self.Q} {self.rt}"

    def t(self, name=None):
        return self.q + (name or self.S)


def deco(c, x, recv, where):
    """Select one more name on x: a method of the type recv."""
    if rnd.random() < 0.6:
        m = f"Mark{c.n}"
        where.append(f"func (_ *{recv}) {m}() {{}}")
        c.body.append(f"{x}.{m}()")


# Each owner returns (x, w, T): x selects the fields, w is the whole struct
# as a target, T its type name in a literal.
def direct(c):
    deco(c, "s", c.S, c.defs)
    return "s", "*s", c.t()


def unstated(c):
    c.decls.append(f"func id{c.n}(s *{c.t()}) *{c.t()} {{ return s }}")
    c.body.append(f"t := id{c.n}(s)")
    deco(c, "t", c.S, c.defs)
    return "t", "*t", c.t()


def alias_method(c):
    c.defs.append(f"type A{c.n} = {c.S}")
    c.defs.append(f"func Get{c.n}(s *{c.S}) *A{c.n} {{ return s }}")
    c.body.append(f"t := {c.q}Get{c.n}(s)")
    deco(c, "t", f"A{c.n}", c.defs)
    return "t", "*t", rnd.choice([c.t(), c.t(f"A{c.n}")])


def defined(c):
    c.decls.append(f"type D{c.n} {c.t()}")
    c.decls.append(f"func conv{c.n}(s *{c.t()}) *D{c.n} {{ return (*D{c.n})(s) }}")
    c.body.append(f"t := conv{c.n}(s)")
    deco(c, "t", f"D{c.n}", c.decls)
    return "t", "*t", f"D{c.n}"


def twin(c):
    c.decls.append(f"type T{c.n} struct{{ {c.fields} }}")
    c.decls.append(f"func conv{c.n}(s *{c.t()}) *T{c.n} {{ return (*T{c.n})(s) }}")
    c.body.append(f"t := conv{c.n}(s)")
    deco(c, "t", f"T{c.n}", c.decls)
    return "t", "*t", f"T{c.n}"


def anonymous(c):
    c.body.append(f"t := (*struct{{ {c.fields} }})(s)")
    return "t", "*t", f"struct{{ {c.fields} }}"


def local_twin(c):
    c.body.append(f"type L{c.n} struct{{ {c.fields} }}")
    c.body.append(f"t := (*L{c.n})(s)")
    return "t", "*t", f"L{c.n}"


def local_defined(c):
    c.body.append(f"type L{c.n} {c.t()}")
    c.body.append(f"t := (*L{c.n})(s)")
    return "t", "*t", f"L{c.n}"


def wrapper(c):
    c.decls.append(f"type W{c.n} struct {{\n\t*{c.t()}\n\tName string\n}}")
    c.decls.append(f"func wrap{c.n}(s *{c.t()}) *W{c.n} {{ return &W{c.n}{{{c.S}: s}} }}")
    if rnd.random() < 0.4:
        c.decls.append(f"type V{c.n} struct{{ *W{c.n} }}")
        c.decls.append(f"func wrap2{c.n}(w *W{c.n}) V{c.n} {{ return V{c.n}{{w}} }}")
        c.body.append(f"t := wrap2{c.n}(wrap{c.n}(s))")
    else:
        c.body.append(f"t := wrap{c.n}(s)")
    if rnd.random() < 0.6:
        c.body.append('t.Name = "n"')
    return "t", f"*t.{c.S}", c.t()


def alias_wrapper(c):
    c.defs.append(f"type A{c.n} = {c.S}")
    c.decls.append(f"type W{c.n} struct {{\n\t*{c.t('A%d' % c.n)}\n\tName string\n}}")
    c.decls.append(f"func wrap{c.n}(s *{c.t()}) *W{c.n} {{ return &W{c.n}{{s, \"\"}} }}")
    c.body.append(f"t := wrap{c.n}(s)")
    c.body.append('t.Name = "n"')
    return "t", f"*t.A{c.n}", c.t()


def local_wrapper(c):
    c.body.append(f"type W{c.n} struct {{\n\t*{c.t()}\n\tName string\n}}")
    c.body.append(f"t := &W{c.n}{{{c.S}: s}}")
    c.body.append('t.Name = "n"')
    return "t", f"*t.{c.S}", c.t()


def anonymous_wrapper(c):
    keys = (f"{c.S}: ", "Name: ") if rnd.random() < 0.5 else ("", "")
    c.body.append(f"t := struct {{\n\t*{c.t()}\n\tName string\n}}{{{keys[0]}s, {keys[1]}\"n\"}}")
    if rnd.random() < 0.5:
        c.body.append('t.Name = "m"')
    return "t", f"*t.{c.S}", c.t()


def generic_wrapper(c):
    c.decls.append(f"type W{c.n}[T any] struct {{\n\t*{c.t()}\n\tValue T\n}}")
    c.decls.append(f"func wrap{c.n}[T any](s *{c.t()}, v T) *W{c.n}[T] {{ return &W{c.n}[T]{{s, v}} }}")
    c.body.append(f"t := wrap{c.n}(s, 1)")
    c.body.append("t.Value = 2")
    return "t", f"*t.{c.S}", c.t()


def holder(c):
    c.decls.append(f"type H{c.n} struct{{ F{c.n} *{c.t()} }}")
    c.decls.append(f"func hold{c.n}(s *{c.t()}) *H{c.n} {{ return &H{c.n}{{F{c.n}: s}} }}")
    c.body.append(f"h := hold{c.n}(s)")
    return f"h.F{c.n}", f"*h.F{c.n}", c.t()


def pointer_type_holder(c):
    eq = rnd.choice(["= ", ""])
    c.decls.append(f"type P{c.n} {eq}*{c.t()}")
    c.decls.append(f"type H{c.n} struct{{ F{c.n} P{c.n} }}")
    c.decls.append(f"func hold{c.n}(s *{c.t()}) *H{c.n} {{ return &H{c.n}{{F{c.n}: s}} }}")
    c.body.append(f"h := hold{c.n}(s)")
    return f"h.F{c.n}", f"*h.F{c.n}", c.t()


def anonymous_holder(c):
    c.body.append(f"h := struct{{ F{c.n} *{c.t()} }}{{F{c.n}: s}}")
    return f"h.F{c.n}", f"*h.F{c.n}", c.t()


def generic_holder(c):
    c.decls.append(f"type H{c.n}[T any] struct{{ F{c.n} *T }}")
    c.decls.append(f"func hold{c.n}[T any](v *T) *H{c.n}[T] {{ return &H{c.n}[T]{{F{c.n}: v}} }}")
    c.body.append(f"h := hold{c.n}(s)")
    return f"h.F{c.n}", f"*h.F{c.n}", c.t()


def nested_holder(c):
    c.decls.append(f"type H{c.n} struct{{ In{c.n} struct{{ F{c.n} []*{c.t()} }} }}")
    c.decls.append(f"func hold{c.n}(s *{c.t()}) *H{c.n} {{ h := &H{c.n}{{}}; h.In{c.n}.F{c.n} = append(h.In{c.n}.F{c.n}, s); return h }}")
    c.body.append(f"h := hold{c.n}(s)")
    return f"h.In{c.n}.F{c.n}[0]", f"*h.In{c.n}.F{c.n}[0]", c.t()


def asserted(c):
    c.body.append("var v any = s")
    c.body.append(f"t, _ := v.(*{c.t()})")
    return "t", "*t", c.t()


def switched(c):
    c.body.append("var v any = s")
    c.body.append(f"var t *{c.t()}")
    c.body.append(f"switch u := v.(type) {{\n\tcase *{c.t()}:\n\t\tt = u\n\t}}")
    return "t", "*t", c.t()


def ranged(c):
    kind = rnd.choice(["slice", "map", "chan", "func"])
    c.body.append(f"var t *{c.t()}")
    if kind == "slice":
        c.decls.append(f"func all{c.n}(s *{c.t()}) []*{c.t()} {{ return []*{c.t()}{{s}} }}")
        c.body.append(f"for _, u := range all{c.n}(s) {{ t = u }}")
    elif kind == "map":
        c.body.append(f"for u := range map[*{c.t()}]bool{{s: true}} {{ t = u }}")
    elif kind == "chan":
        c.body.append(f"ch := make(chan *{c.t()}, 1)\n\tch <- s\n\tclose(ch)")
        c.body.append("for u := range ch { t = u }")
    else:
        c.decls.append(f"func seq{c.n}(s *{c.t()}) func(func(int, *{c.t()}) bool) {{ return func(y func(int, *{c.t()}) bool) {{ y(0, s) }} }}")
        c.body.append(f"for _, u := range seq{c.n}(s) {{ t = u }}")
    return "t", "*t", c.t()


def called(c):
    c.body.append(f"get := func() *{c.t()} {{ return s }}")
    return "get()", "*get()", c.t()


def param_interface(c):
    c.decls.append(f"func as{c.n}[P interface{{ *{c.t()} }}](p P) *{c.t()} {{ return p }}")
    c.body.append(f"t := as{c.n}(s)")
    deco(c, "t", c.S, c.defs)
    return "t", "*t", c.t()


def library_holder(c):
    c.std.add('"database/sql"')
    c.body.append(f"h := sql.Null[*{c.t()}]{{V: s}}")
    return "h.V", "*h.V", c.t()


# Owners in a package farN that does not import the package of S. The store
# is theirs, the drawn one is not used.
def far(c, decl, call):
    c.far = f"package far{c.n}\n\n" + (imports({ROUTERS[c.fw][0]}) if c.rt in decl else "") + decl
    c.body.append(call)


def far_anonymous(c):
    far(c, f"func Set(t *struct{{ {c.fields} }}) {{ t.{c.R}, t.{c.Q} = t.{c.Q}, t.{c.R} }}\n",
        f"far{c.n}.Set((*struct{{ {c.fields} }})(s))")


def far_twin(c):
    far(c, f"type T struct{{ {c.fields} }}\n\nfunc id(t *T) *T {{ return t }}\n\n"
        f"func Set(t *T) {{\n\tu := id(t)\n\tu.{c.R}, u.{c.Q} = u.{c.Q}, u.{c.R}\n}}\n", f"far{c.n}.Set((*far{c.n}.T)(s))")


def far_generic(c):
    c.mode = "two"
    store = rnd.choice(["for _, p := range b.All {\n\t\t*p = v\n\t}", "p := b.top()\n\t*p = v", "*b.top() = v", "*b.All[0] = v"])
    far(c, "type Box[T any] struct{ All []*T }\n\nfunc (b *Box[T]) top() *T { return b.All[0] }\n\n"
        f"func (b *Box[T]) Set(v T) {{\n\t{store}\n}}\n", f"(&far{c.n}.Box[{c.t()}]{{All: []*{c.t()}{{s}}}}).Set(*o2)")


# An owner that is not s: the store changes nothing the route is on.
def other_struct(c):
    c.decls.append(f"type O{c.n} struct {{\n\t{c.fields}\n\tKind int\n}}")
    c.body.append(f"o := &O{c.n}{{{c.R}: s.{c.R}, {c.Q}: s.{c.Q}}}")
    return "o", "*o", None


OWNERS = [direct, unstated, alias_method, defined, twin, anonymous, local_twin, local_defined, wrapper, alias_wrapper,
          local_wrapper, anonymous_wrapper, generic_wrapper, holder, pointer_type_holder, anonymous_holder, generic_holder,
          nested_holder, asserted, switched, ranged, called, param_interface, library_holder, far_anonymous, far_twin, far_generic, other_struct]


def swap(c, x, w, T): c.body.append(f"{x}.{c.R}, {x}.{c.Q} = {x}.{c.Q}, {x}.{c.R}")
def single(c, x, w, T): c.body.append(f"{x}.{c.R} = {x}.{c.Q}")
def tupled(c, x, w, T): c.body.append(f"{x}.{c.R}, _ = {x}.{c.Q}, 0")
def positional(c, x, w, T): c.body.append(f"{w} = {T}{{{x}.{c.Q}, {x}.{c.R}}}")
def keyed(c, x, w, T): c.body.append(f"{w} = {T}{{{c.R}: {x}.{c.Q}, {c.Q}: {x}.{c.R}}}")
def copied(c, x, w, T): c.body.append(f"{w} = *o2" if T == c.t() else f"{w} = {T}(*o2)")
def through_value(c, x, w, T): c.body.append(f"v2 := {w}\n\tv2.{c.R}, v2.{c.Q} = v2.{c.Q}, v2.{c.R}\n\t{w} = v2")
def addressed(c, x, w, T): c.body.append(f"pp := &{x}.{c.R}\n\t*pp = {x}.{c.Q}")
def ranged_target(c, x, w, T): c.body.append(f"for _, {x}.{c.R} = range []{c.rt}{{{x}.{c.Q}}} {{\n\t}}")


def received(c, x, w, T):
    c.body.append(f"rc := make(chan {c.rt}, 1)\n\trc <- {x}.{c.Q}\n\tselect {{\n\tcase {x}.{c.R} = <-rc:\n\t}}")


def generic_field(c, x, w, T):
    c.decls.append(f"func set{c.n}[T any](p *T, v T) {{ *p = v }}")
    c.body.append(f"set{c.n}(&{x}.{c.R}, {x}.{c.Q})")


def generic_whole(c, x, w, T):
    c.decls.append(f"func set{c.n}[T any](p *T, v T) {{ *p = v }}")
    src = f"{T}(*o2)" if c.mode == "two" else f"{T}{{{x}.{c.Q}, {x}.{c.R}}}"
    c.body.append(f"set{c.n}(&({w}), {src})")


def in_closure(c, x, w, T): c.body.append(f"func() {{ {x}.{c.R} = {x}.{c.Q} }}()")
def nothing(c, x, w, T): c.body.append(f"_ = {x}")


STORES = [swap, single, tupled, positional, keyed, copied, through_value, addressed, ranged_target, received,
          generic_field, generic_whole, in_closure, nothing]
WHOLE = [positional, keyed, copied, through_value, generic_whole]


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


def imports(names):
    return "import (\n" + "".join(f"\t{n}\n" for n in sorted(names)) + ")\n\n" if names else ""


def build(n):
    c = Case(n)
    owner = rnd.choice(OWNERS)
    store = rnd.choice([s for s in STORES if owner is not other_struct or s not in WHOLE])
    if store is copied:
        c.mode = "two"
    target = owner(c)
    if target:
        store(c, *target)
    imp, rt, root, subs, reg = ROUTERS[c.fw]
    struct = f"type {c.S} struct{{ {c.fields} }}\n"
    base = f"cases/c{n}"
    body = "\n\t".join(c.body)
    mutate = "\n\n".join(c.decls) + f"\n\nfunc Mutate{n}(s, o2 *{c.t()}) {{\n\t_ = o2\n\t{body}\n}}\n"
    router = c.std | ({imp} if c.rt in mutate else set())
    files = {}
    if c.far:
        files[f"{base}/far{n}/far.go"] = c.far
        router.add(f'"example.com/stores/{base}/far%d"' % n)
    if c.split:
        here = f'"example.com/stores/{base}/def%d"' % n
        files[f"{base}/def{n}/def.go"] = f"package def{n}\n\n" + imports({imp}) + struct + "\n" + "\n\n".join(c.defs) + "\n"
        files[f"{base}/conf{n}/conf.go"] = f"package conf{n}\n\n" + imports(router | {here}) + mutate
        call, extra = f"conf{n}.Mutate{n}", {here, f'"example.com/stores/{base}/conf{n}"'}
    else:
        files[f"{base}/conf.go"] = f"package c{n}\n\n" + imports(router) + "\n\n".join(c.defs) + "\n\n" + mutate
        call, extra = f"Mutate{n}", set()
    if c.mode == "one":
        make = f"s := &{c.t()}{{{c.R}: a, {c.Q}: b}}\n\t{call}(s, s)"
    else:
        # Every third case declares both owners in one statement.
        first, second = (f"s := &{c.t()}{{}}", f"\n\to := &{c.t()}{{}}") if n % 3 else (f"s, o := &{c.t()}{{}}, &{c.t()}{{}}", "")
        make = (f"{first}\n\ts.{c.R} = a\n\ts.{c.Q} = b{second}\n\to.{c.R} = b\n\to.{c.Q} = a\n\t{call}(s, o)")
    serve = (f"package c{n}\n\n" + imports({'"net/http"', imp} | extra) + ("" if c.split else struct + "\n") +
             "func hit(w http.ResponseWriter, r *http.Request) { w.WriteHeader(299) }\n\n"
             f"func Serve() error {{\n\troot := {root}\n\t{subs}\n\t{make}\n\ts.{c.R}.{reg}\n\treturn http.ListenAndServe(\":8080\", root)\n}}\n")
    for p, text in files.items():
        write(f"{OUT}/src/{p}", text)
        write(f"{OUT}/run/{p}", text)
    write(f"{OUT}/src/{base}/serve.go", serve)
    write(f"{OUT}/run/{base}/serve.go", serve.replace('http.ListenAndServe(":8080", root)', f"probe.Do({n}, root)")
          .replace('"net/http"', '"net/http"\n\t"example.com/stores/probe"'))
    return {"case": n, "router": c.fw, "owner": owner.__name__, "store": store.__name__ if target else "own", "split": c.split, "writes": c.mode}


cases = [build(n) for n in range(COUNT)]
write(f"{OUT}/cases.json", "".join(json.dumps(c) + "\n" for c in cases))
MOD = ("module example.com/stores\n\ngo 1.24\n\nrequire (\n\tgithub.com/gin-gonic/gin v1.12.0\n"
       "\tgithub.com/go-chi/chi/v5 v5.2.3\n\tgithub.com/gorilla/mux v1.8.1\n)\n")
write(f"{OUT}/src/go.mod", MOD)
write(f"{OUT}/run/go.mod", MOD)
write(f"{OUT}/run/probe/probe.go", '''package probe

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func Do(n int, root http.Handler) error {
	served := ""
	for _, p := range []string{"/a/x", "/b/x"} {
		w := httptest.NewRecorder()
		root.ServeHTTP(w, httptest.NewRequest("GET", "http://h"+p, nil))
		if w.Code == 299 {
			served += " " + p
		}
	}
	fmt.Printf("%d%s\\n", n, served)
	return nil
}
''')
write(f"{OUT}/run/main.go", "package main\n\nimport (\n" + "".join(f'\t"example.com/stores/cases/c{n}"\n' for n in range(COUNT)) +
      ")\n\nfunc main() {\n" + "".join(f"\t_ = c{n}.Serve()\n" for n in range(COUNT)) + "}\n")
