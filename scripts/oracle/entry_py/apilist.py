"""apilist.py: the public API listing of the Python entry libraries (T104).

The generator of the Python library API audit (an internal record of the
project; one row per public item of every admitted release). It reads the published wheels
of every admitted release (releases.json next to this file) as zip archives
and parses their modules with CPython's own `ast`; it never imports or runs
library code. For each library it writes one JSON object per public item
reached from the entry modules and classes below:

    {"library", "module", "kind", "name", "signature", "releases", "pos"}

- `kind`: `module`, `export` (a name an entry module binds or lists in
  `__all__`, resolved to its definition), `function` (a module-level
  function of an entry module), `class`, `constructor` (`__init__`),
  `method`, `async method`, `classmethod`, `staticmethod`, `property`,
  `setter`, `attribute` (a class-level binding), `instance attribute`
  (`self.x = ...` in a method), `parameter` (a parameter of a callable the
  claim rows read, `name` = `Callable(param)`);
- `name`: `Class.member` for members (the class that defines it: inherited
  members are listed once, on the defining class, which is listed because
  a reached class has it in its bases);
- `signature`: at the newest admitted release that has the item;
- `releases`: the admitted releases that have it, as ranges over the
  admitted order (`8.1.0..8.5.1`, comma-separated when there are gaps);
- `pos`: `file:line@release` of the definition at that newest release.

Usage (python -I, CPython 3.14):

    python3 -I apilist.py RELEASES_JSON WHEEL_DIR OUT_DIR [LIBRARY...]

writes OUT_DIR/list-<library>.jsonl. Wheels are named as on PyPI and
checked against releases.json's sha256. Bash and Windows Git Bash safe (no
shell); no network.
"""
import ast
import hashlib
import json
import os
import sys
import zipfile

# Entry modules and the classes whose members are listed, per library.
# `modules`: every top-level name of these modules is listed (an `__init__`
# only by its exports); `classes`: (module, class) whose members are listed
# together with every class of the package in their bases; `params`:
# callables whose parameters are listed (the registration surface).
CONFIG = {
    "click": {
        "package": "click",
        "modules": ["click"],
        "classes": [("click.core", c) for c in (
            "Context", "BaseCommand", "Command", "MultiCommand", "Group", "CommandCollection",
            "Parameter", "Option", "Argument")],
        "params": ["click.decorators.command", "click.decorators.group", "click.core.Group.command",
                   "click.core.Group.group", "click.core.Group.add_command", "click.core.MultiCommand.add_command",
                   "click.core.Command.__init__", "click.core.Group.__init__", "click.core.MultiCommand.__init__",
                   "click.core.BaseCommand.__init__", "click.core.Command.main", "click.core.BaseCommand.main",
                   "click.core.Context.__init__"],
    },
    "typer": {
        "package": "typer",
        "modules": ["typer", "typer.main"],
        "classes": [("typer.main", "Typer"), ("typer.models", "TyperInfo"), ("typer.models", "CommandInfo"),
                    ("typer.models", "DefaultPlaceholder"), ("typer.core", "TyperGroup"),
                    ("typer.core", "TyperCommand"), ("typer.models", "Context")],
        "params": ["typer.main.Typer.__init__", "typer.main.Typer.command", "typer.main.Typer.callback",
                   "typer.main.Typer.add_typer", "typer.main.Typer.__call__", "typer.main.run",
                   "typer.main.get_command", "typer.params.Option", "typer.params.Argument"],
    },
    "mcp": {
        "package": "mcp",
        "modules": ["mcp.server", "mcp.server.fastmcp", "mcp.server.mcpserver"],
        "classes": [("mcp.server.fastmcp.server", "FastMCP"), ("mcp.server.fastmcp.server", "Context"),
                    ("mcp.server.fastmcp.tools.base", "Tool"),
                    ("mcp.server.fastmcp.tools.tool_manager", "ToolManager"),
                    ("mcp.server.mcpserver.server", "MCPServer"), ("mcp.server.mcpserver.context", "Context"),
                    ("mcp.server.mcpserver.tools.base", "Tool"),
                    ("mcp.server.mcpserver.tools.tool_manager", "ToolManager"),
                    ("mcp.server.lowlevel.server", "Server")],
        "params": ["mcp.server.fastmcp.server.FastMCP.__init__", "mcp.server.fastmcp.server.FastMCP.tool",
                   "mcp.server.fastmcp.server.FastMCP.add_tool", "mcp.server.fastmcp.server.FastMCP.remove_tool",
                   "mcp.server.fastmcp.server.FastMCP.run",
                   "mcp.server.fastmcp.tools.base.Tool.from_function",
                   "mcp.server.mcpserver.server.MCPServer.__init__", "mcp.server.mcpserver.server.MCPServer.tool",
                   "mcp.server.mcpserver.server.MCPServer.add_tool",
                   "mcp.server.mcpserver.server.MCPServer.remove_tool",
                   "mcp.server.mcpserver.server.MCPServer.run",
                   "mcp.server.mcpserver.tools.base.Tool.from_function",
                   "mcp.server.lowlevel.server.Server.__init__"],
    },
    "fastmcp": {
        "package": "fastmcp",
        "modules": ["fastmcp", "fastmcp.tools"],
        "classes": [("fastmcp.server.server", "FastMCP"), ("fastmcp.server.context", "Context"),
                    ("fastmcp.tools.tool", "Tool"), ("fastmcp.tools.tool", "FunctionTool"),
                    ("fastmcp.tools.function_tool", "FunctionTool"),
                    ("fastmcp.tools.tool_manager", "ToolManager")],
        "params": ["fastmcp.server.server.FastMCP.__init__", "fastmcp.server.server.FastMCP.tool",
                   "fastmcp.server.server.FastMCP.add_tool", "fastmcp.server.server.FastMCP.mount",
                   "fastmcp.server.server.FastMCP.import_server", "fastmcp.server.server.FastMCP.run",
                   "fastmcp.tools.tool.tool", "fastmcp.tools.function_tool.tool",
                   "fastmcp.tools.tool.Tool.from_function", "fastmcp.tools.tool.FunctionTool.from_function",
                   "fastmcp.tools.function_tool.FunctionTool.from_function"],
    },
}


def vkey(v):
    return tuple(int(x) for x in v.split("."))


class Package:
    """The modules of one release, parsed (never imported)."""

    def __init__(self, wheel, package):
        self.mods = {}
        with zipfile.ZipFile(wheel) as z:
            for n in z.namelist():
                if not n.endswith(".py") or not (n.startswith(package + "/")):
                    continue
                mod = n[:-3].replace("/", ".")
                if mod.endswith(".__init__"):
                    mod = mod[: -len(".__init__")]
                text = z.read(n).decode("utf-8")
                try:
                    tree = ast.parse(text, filename=n)
                except SyntaxError:
                    continue
                self.mods[mod] = (n, tree)
        self.package = package

    def is_pkg(self, mod):
        n, _ = self.mods[mod]
        return n.endswith("__init__.py")

    def absolute(self, mod, node):
        """The absolute module of an ImportFrom node in mod."""
        if node.level == 0:
            return node.module
        parts = mod.split(".")
        if not self.is_pkg(mod):
            parts = parts[:-1]
        parts = parts[: len(parts) - (node.level - 1)]
        return ".".join(parts + ([node.module] if node.module else []))

    def top(self, mod):
        """Top-level bindings of a module: name -> (kind, node) where kind is
        def, class, assign or import (import: (module, name))."""
        _, tree = self.mods[mod]
        out = {}

        def visit(body):
            for st in body:
                if isinstance(st, (ast.FunctionDef, ast.AsyncFunctionDef)):
                    out.setdefault(st.name, ("def", st))
                    if not any(isinstance(d, ast.Name) and d.id == "overload" or
                               isinstance(d, ast.Attribute) and d.attr == "overload" for d in st.decorator_list):
                        out[st.name] = ("def", st)
                elif isinstance(st, ast.ClassDef):
                    out[st.name] = ("class", st)
                elif isinstance(st, ast.Assign):
                    for t in st.targets:
                        if isinstance(t, ast.Name):
                            out[t.id] = ("assign", st)
                elif isinstance(st, ast.AnnAssign) and isinstance(st.target, ast.Name):
                    out[st.target.id] = ("assign", st)
                elif isinstance(st, ast.ImportFrom):
                    src = self.absolute(mod, st)
                    for a in st.names:
                        if a.name != "*":
                            out.setdefault(a.asname or a.name, ("import", (src, a.name, st)))
                elif isinstance(st, ast.If):
                    visit(st.body)
                    visit(st.orelse)
                elif isinstance(st, ast.Try):
                    visit(st.body)
                    for h in st.handlers:
                        visit(h.body)
                    visit(st.orelse)
        visit(tree.body)
        # Names a module-level __getattr__ hands out (lazy exports).
        ga = out.get("__getattr__")
        if ga and ga[0] == "def":
            for st in ast.walk(ga[1]):
                if isinstance(st, ast.ImportFrom):
                    src = self.absolute(mod, st)
                    for a in st.names:
                        out.setdefault(a.asname or a.name, ("import", (src, a.name, st)))
        return out

    def all_names(self, mod):
        _, tree = self.mods[mod]
        for st in tree.body:
            if isinstance(st, (ast.Assign, ast.AnnAssign)):
                targets = st.targets if isinstance(st, ast.Assign) else [st.target]
                if any(isinstance(t, ast.Name) and t.id == "__all__" for t in targets) and st.value is not None:
                    try:
                        return list(ast.literal_eval(st.value))
                    except ValueError:
                        return None
        return None

    def resolve(self, mod, name, depth=0):
        """Follow imports inside the package to the defining module and node:
        (mod, kind, node) or (external module, 'external', None)."""
        if depth > 12 or mod not in self.mods:
            return (mod, "external", None)
        b = self.top(mod).get(name)
        if b is None:
            sub = mod + "." + name
            if sub in self.mods:
                return (sub, "module", None)
            return (mod, "missing", None)
        kind, node = b
        if kind != "import":
            return (mod, kind, node)
        src, orig, _ = node
        if src and (src == self.package or src.startswith(self.package + ".")):
            # `from pkg import submodule`: the submodule, unless the package
            # binds the name itself.
            if src + "." + orig in self.mods and (src not in self.mods or orig not in self.top(src)):
                return (src + "." + orig, "module", None)
            return self.resolve(src, orig, depth + 1)
        return (src, "external", None)


def unparse(node):
    try:
        return ast.unparse(node)
    except Exception:  # noqa: BLE001
        return "?"


def fsig(fn):
    prefix = "async def " if isinstance(fn, ast.AsyncFunctionDef) else "def "
    s = prefix + fn.name + "(" + unparse(fn.args) + ")"
    if fn.returns is not None:
        s += " -> " + unparse(fn.returns)
    return " ".join(s.split())


def decorators(fn):
    out = []
    for d in fn.decorator_list:
        t = d.func if isinstance(d, ast.Call) else d
        out.append(unparse(t))
    return out


def class_members(cls):
    """(kind, name, signature, line) of a class body and of self.x stores."""
    out = []
    seen = {}
    for st in cls.body:
        if isinstance(st, (ast.FunctionDef, ast.AsyncFunctionDef)):
            decs = decorators(st)
            if any(d.endswith("overload") for d in decs):
                if st.name in seen:
                    continue
            if "property" in decs or any(d.endswith(".cached_property") or d == "cached_property" for d in decs):
                kind = "property"
            elif any(d.endswith(".setter") or d.endswith(".deleter") for d in decs):
                kind = "setter"
            elif "classmethod" in decs:
                kind = "classmethod"
            elif "staticmethod" in decs:
                kind = "staticmethod"
            elif st.name == "__init__":
                kind = "constructor"
            elif isinstance(st, ast.AsyncFunctionDef):
                kind = "async method"
            else:
                kind = "method"
            key = (kind if kind == "setter" else "fn", st.name)
            if key in seen and not any(d.endswith("overload") for d in decs):
                out[seen[key]] = (kind, st.name, fsig(st), st.lineno)
                continue
            if key in seen:
                continue
            seen[key] = len(out)
            out.append((kind, st.name, fsig(st), st.lineno))
        elif isinstance(st, ast.AnnAssign) and isinstance(st.target, ast.Name):
            key = ("attr", st.target.id)
            if key not in seen:
                seen[key] = len(out)
                sig = st.target.id + ": " + unparse(st.annotation)
                out.append(("attribute", st.target.id, " ".join(sig.split())[:200], st.lineno))
        elif isinstance(st, ast.Assign):
            for t in st.targets:
                if isinstance(t, ast.Name) and ("attr", t.id) not in seen:
                    seen[("attr", t.id)] = len(out)
                    out.append(("attribute", t.id, t.id + " = " + " ".join(unparse(st.value).split())[:120], st.lineno))
    names = {n for _, n, _, _ in out}
    inst = {}
    for st in ast.walk(cls):
        if isinstance(st, (ast.FunctionDef, ast.AsyncFunctionDef)) and st.args.args and st.args.args[0].arg == "self":
            for sub in ast.walk(st):
                targets = []
                if isinstance(sub, ast.Assign):
                    targets = sub.targets
                elif isinstance(sub, (ast.AnnAssign, ast.AugAssign)):
                    targets = [sub.target]
                for t in targets:
                    for tt in ([t] if not isinstance(t, ast.Tuple) else t.elts):
                        if isinstance(tt, ast.Attribute) and isinstance(tt.value, ast.Name) and tt.value.id == "self":
                            if tt.attr not in names and tt.attr not in inst:
                                inst[tt.attr] = tt.lineno
    for n, line in inst.items():
        out.append(("instance attribute", n, "self." + n, line))
    return out


def list_release(pkg, cfg, version):
    """Items of one release: key -> (signature, pos)."""
    items = {}

    def add(module, kind, name, sig, path, line):
        items[(module, kind, name)] = (sig, f"{path}:{line}@{version}")

    classes = []
    for mod in cfg["modules"]:
        if mod not in pkg.mods:
            continue
        path, tree = pkg.mods[mod]
        add(mod, "module", mod, "", path, 1)
        top = pkg.top(mod)
        exported = pkg.all_names(mod)
        if exported is None:
            # No __all__: the public names the module binds, less names it
            # imports from outside the package (typing helpers and the like).
            exported = [n for n, (k, _) in top.items() if not n.startswith("_") or n == "__getattr__"]
            exported = [n for n in exported if top[n][0] != "import" or (top[n][1][0] or "").startswith(cfg["package"])]
        if not pkg.is_pkg(mod):
            exported = sorted(set(exported) | {n for n, (k, _) in top.items() if k in ("def", "class")})
        for name in sorted(set(exported)):
            dmod, kind, node = pkg.resolve(mod, name)
            if kind == "def":
                sig, line, dpath = fsig(node), node.lineno, pkg.mods[dmod][0]
                k = "function" if dmod == mod else "export"
            elif kind == "class":
                bases = ", ".join(unparse(b) for b in node.bases)
                sig, line, dpath = f"class {node.name}({bases})", node.lineno, pkg.mods[dmod][0]
                k = "class" if dmod == mod else "export"
                classes.append((dmod, node.name))
            elif kind == "assign":
                sig = " ".join(unparse(node).split())[:160]
                line, dpath, k = node.lineno, pkg.mods[dmod][0], ("variable" if dmod == mod else "export")
            elif kind == "module":
                sig, line, dpath, k = "module " + dmod, 1, path, "export"
            else:
                sig, line, dpath, k = f"from {dmod} ({kind})", 1, path, "export"
            if k == "export":
                sig = f"{name} = {dmod}.{getattr(node, 'name', name)}: {sig}" if kind in ("def", "class", "assign") else sig
            add(mod, k, name, sig, dpath, line)
    # Member listing: the configured classes and the package classes in
    # their bases (transitively).
    todo = [c for c in cfg["classes"]]
    done = set()
    while todo:
        mod, cname = todo.pop()
        if (mod, cname) in done or mod not in pkg.mods:
            continue
        dmod, kind, node = pkg.resolve(mod, cname)
        if kind != "class" or (dmod, cname) in done:
            continue
        done.add((mod, cname))
        done.add((dmod, cname))
        path = pkg.mods[dmod][0]
        bases = ", ".join(unparse(b) for b in node.bases)
        add(dmod, "class", cname, f"class {cname}({bases})", path, node.lineno)
        for kind2, n, sig, line in class_members(node):
            add(dmod, kind2, f"{cname}.{n}", sig, path, line)
        for b in node.bases:
            bname = b.value if isinstance(b, ast.Subscript) else b
            if isinstance(bname, ast.Name):
                todo.append((dmod, bname.id))
            elif isinstance(bname, ast.Attribute):
                # `_click.core.Group`: a module alias inside the package,
                # followed attribute by attribute.
                chain = []
                v = bname
                while isinstance(v, ast.Attribute):
                    chain.insert(0, v.attr)
                    v = v.value
                if isinstance(v, ast.Name):
                    m, k, _ = pkg.resolve(dmod, v.id)
                    while k == "module" and len(chain) > 1:
                        m, k, _ = pkg.resolve(m, chain.pop(0))
                    if k == "module":
                        todo.append((m, chain[0]))
    # Parameters of the registration surface.
    for dotted in cfg["params"]:
        parts = dotted.split(".")
        fn = None
        for cut in range(len(parts) - 1, 0, -1):
            mod = ".".join(parts[:cut])
            if mod in pkg.mods:
                rest = parts[cut:]
                break
        else:
            continue
        dmod, kind, node = pkg.resolve(mod, rest[0])
        if kind == "def" and len(rest) == 1:
            fn = node
        elif kind == "class" and len(rest) == 2:
            cands = [st for st in node.body if isinstance(st, (ast.FunctionDef, ast.AsyncFunctionDef)) and st.name == rest[1]]
            real = [c for c in cands if not any(d.endswith("overload") for d in decorators(c))]
            fn = (real or cands or [None])[-1]
        if fn is None:
            continue
        label = ".".join(rest)
        a = fn.args
        pos = a.posonlyargs + a.args
        defaults = [None] * (len(pos) - len(a.defaults)) + list(a.defaults)
        entries = []
        for p, d in zip(pos, defaults):
            entries.append((p, d, ""))
        if a.vararg:
            entries.append((a.vararg, None, "*"))
        for p, d in zip(a.kwonlyargs, a.kw_defaults):
            entries.append((p, d, ""))
        if a.kwarg:
            entries.append((a.kwarg, None, "**"))
        for p, d, star in entries:
            if p.arg in ("self", "cls"):
                continue
            sig = star + p.arg
            if p.annotation is not None:
                sig += ": " + unparse(p.annotation)
            if d is not None:
                sig += " = " + unparse(d)
            add(dmod, "parameter", f"{label}({star}{p.arg})", " ".join(sig.split())[:200], pkg.mods[dmod][0], p.lineno)
    return items


def ranges(present, order):
    out, start, prev = [], None, None
    for v in order:
        if v in present:
            if start is None:
                start = v
            prev = v
        elif start is not None:
            out.append(start if start == prev else f"{start}..{prev}")
            start = None
    if start is not None:
        out.append(start if start == prev else f"{start}..{prev}")
    return ", ".join(out)


def main(argv):
    if len(argv) < 4:
        sys.exit("usage: apilist.py RELEASES_JSON WHEEL_DIR OUT_DIR [LIBRARY...]")
    releases = json.load(open(argv[1]))
    wheels, out = argv[2], argv[3]
    os.makedirs(out, exist_ok=True)
    libs = argv[4:] or list(CONFIG)
    for lib in libs:
        cfg = CONFIG[lib]
        rels = sorted(releases[lib], key=lambda r: vkey(r["version"]))
        order = [r["version"] for r in rels]
        union = {}
        for r in rels:
            path = os.path.join(wheels, r["wheel"])
            digest = hashlib.sha256(open(path, "rb").read()).hexdigest()
            if digest != r["sha256"]:
                sys.exit(f"{r['wheel']}: sha256 {digest}, releases.json has {r['sha256']}")
            pkg = Package(path, cfg["package"])
            for k, (sig, pos) in list_release(pkg, cfg, r["version"]).items():
                e = union.setdefault(k, {"present": set()})
                e["present"].add(r["version"])
                e["signature"], e["pos"] = sig, pos  # newest wins (ascending order)
        with open(os.path.join(out, f"list-{lib}.jsonl"), "w") as f:
            for (module, kind, name), e in sorted(union.items()):
                f.write(json.dumps({"library": lib, "module": module, "kind": kind, "name": name,
                                    "signature": e["signature"], "releases": ranges(e["present"], order),
                                    "pos": e["pos"]}, ensure_ascii=False, sort_keys=True) + "\n")
        print(f"apilist: {lib}: {len(union)} items over {len(order)} releases")


if __name__ == "__main__":
    main(sys.argv)
