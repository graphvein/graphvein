"""apifollow.py: change points of the functions behind the read rows (T104).

The behaviour-line generator of the Python library API audit
(an internal record of the project). For every admitted release of a library
(releases.json next to this file) it parses the wheel's modules with `ast`
(never imports them) and hashes each function the read rows depend on
(FOLLOW below): the `ast.dump` of the definition without positions and
without its docstring. A function whose hash changes between two adjacent
admitted releases is a change point; every change point must be read
before the release is admitted (the audit's behaviour lines say what each
one changed).

Usage (python -I, CPython 3.14):

    python3 -I apifollow.py RELEASES_JSON WHEEL_DIR [LIBRARY...]
        prints, per library and function, the release groups with equal
        hashes (`a..b`) and `-` where the function does not exist;
    python3 -I apifollow.py --semantic RELEASES_JSON WHEEL_DIR [LIBRARY...]
        the same with docstrings, annotations, `cast` wrappers and
        `if TYPE_CHECKING:` blocks removed before hashing (the change
        points that remain are the ones to read);
    python3 -I apifollow.py --diff RELEASES_JSON WHEEL_DIR LIBRARY NAME A B
        prints a unified diff of the function's source between releases A
        and B (to read a change point).
"""
import ast
import difflib
import hashlib
import json
import os
import sys
import zipfile

FOLLOW = {
    "click": [
        "click.decorators.command", "click.decorators.group", "click.decorators._param_memo",
        "click.decorators.option", "click.decorators.argument", "click.decorators.pass_context",
        "click.decorators.make_pass_decorator", "click.decorators.version_option",
        "click.core.Command.__init__", "click.core.Command.main", "click.core.Command.__call__",
        "click.core.Command.make_context", "click.core.Command.parse_args", "click.core.Command.invoke",
        "click.core.BaseCommand.__init__", "click.core.BaseCommand.main", "click.core.BaseCommand.__call__",
        "click.core.BaseCommand.make_context",
        "click.core.MultiCommand.__init__", "click.core.MultiCommand.invoke", "click.core.MultiCommand.resolve_command",
        "click.core.MultiCommand.result_callback",
        "click.core.Group.__init__", "click.core.Group.add_command", "click.core.Group.command",
        "click.core.Group.group", "click.core.Group.get_command", "click.core.Group.list_commands",
        "click.core.Group.invoke", "click.core.Group.resolve_command", "click.core.Group.result_callback",
        "click.core.CommandCollection.get_command", "click.core.CommandCollection.list_commands",
        "click.core.Context.__init__", "click.core.Context.invoke", "click.core.Context.forward",
        "click.core._check_multicommand", "click.core._check_nested_chain",
        "click.core.Parameter.__init__", "click.core.Option.__init__", "click.core.Argument.__init__",
        "click.core.Option._parse_decls", "click.core.Argument._parse_decls",
        "click.utils._detect_program_name", "click.utils._expand_args",
    ],
    "typer": [
        "typer.main.Typer.__init__", "typer.main.Typer.command", "typer.main.Typer.callback",
        "typer.main.Typer.add_typer", "typer.main.Typer.__call__",
        "typer.main.get_command", "typer.main.get_group", "typer.main.get_group_from_info",
        "typer.main.get_command_from_info", "typer.main.solve_typer_info_defaults",
        "typer.main.solve_typer_info_help", "typer.main.get_command_name",
        "typer.main.get_params_convertors_ctx_param_name_from_function", "typer.main.get_click_param",
        "typer.main.get_click_type", "typer.main.run", "typer.main.get_params_from_function",
        "typer.utils.get_params_from_function", "typer.main._get_command_name",
        "typer.core.TyperGroup.__init__", "typer.core.TyperGroup.list_commands",
        "typer.core.TyperGroup.get_command", "typer.core.TyperGroup.add_command",
        "typer.core.TyperGroup.resolve_command", "typer.core.TyperGroup.main",
        "typer.core.TyperCommand.__init__", "typer.core.TyperCommand.main",
        "typer.core._main", "typer.core.TyperOption.__init__", "typer.core.TyperArgument.__init__",
        "typer.models.TyperInfo.__init__", "typer.models.CommandInfo.__init__",
        "typer._click.core.Command.main", "typer._click.core.Command.make_context",
        "typer._click.core.Context.__init__",
    ],
    "mcp": [
        "mcp.server.fastmcp.server.FastMCP.__init__", "mcp.server.fastmcp.server.FastMCP.tool",
        "mcp.server.fastmcp.server.FastMCP.add_tool", "mcp.server.fastmcp.server.FastMCP.remove_tool",
        "mcp.server.fastmcp.server.FastMCP.run", "mcp.server.fastmcp.server.FastMCP.list_tools",
        "mcp.server.fastmcp.server.FastMCP.call_tool", "mcp.server.fastmcp.server.FastMCP._setup_handlers",
        "mcp.server.fastmcp.tools.tool_manager.ToolManager.__init__",
        "mcp.server.fastmcp.tools.tool_manager.ToolManager.add_tool",
        "mcp.server.fastmcp.tools.tool_manager.ToolManager.remove_tool",
        "mcp.server.fastmcp.tools.tool_manager.ToolManager.list_tools",
        "mcp.server.fastmcp.tools.base.Tool.from_function",
        "mcp.server.fastmcp.utilities.func_metadata.func_metadata",
        "mcp.server.fastmcp.utilities.func_metadata._get_typed_signature",
        "mcp.server.mcpserver.server.MCPServer.__init__", "mcp.server.mcpserver.server.MCPServer.tool",
        "mcp.server.mcpserver.server.MCPServer.add_tool", "mcp.server.mcpserver.server.MCPServer.remove_tool",
        "mcp.server.mcpserver.server.MCPServer.run", "mcp.server.mcpserver.server.MCPServer.list_tools",
        "mcp.server.mcpserver.server.MCPServer.call_tool",
        "mcp.server.mcpserver.tools.tool_manager.ToolManager.__init__",
        "mcp.server.mcpserver.tools.tool_manager.ToolManager.add_tool",
        "mcp.server.mcpserver.tools.tool_manager.ToolManager.remove_tool",
        "mcp.server.mcpserver.tools.tool_manager.ToolManager.list_tools",
        "mcp.server.mcpserver.tools.base.Tool.from_function",
        "mcp.server.mcpserver.utilities.func_metadata.func_metadata",
    ],
    "fastmcp": [
        "fastmcp.server.server.FastMCP.__init__", "fastmcp.server.server.FastMCP.tool",
        "fastmcp.server.server.FastMCP.add_tool", "fastmcp.server.server.FastMCP.remove_tool",
        "fastmcp.server.server.FastMCP.mount", "fastmcp.server.server.FastMCP.import_server",
        "fastmcp.server.server.FastMCP.run", "fastmcp.server.server.FastMCP.get_tools",
        "fastmcp.server.server.FastMCP.list_tools", "fastmcp.server.server.FastMCP._list_tools",
        "fastmcp.server.server.FastMCP._list_tools_mcp", "fastmcp.server.server.FastMCP.add_provider",
        "fastmcp.server.server.FastMCP.disable", "fastmcp.server.server.FastMCP.enable",
        "fastmcp.tools.tool_manager.ToolManager.add_tool", "fastmcp.tools.tool_manager.ToolManager.list_tools",
        "fastmcp.tools.tool_manager.ToolManager._load_tools",
        "fastmcp.tools.tool.Tool.from_function", "fastmcp.tools.tool.FunctionTool.from_function",
        "fastmcp.tools.tool.ParsedFunction.from_function", "fastmcp.tools.tool.tool",
        "fastmcp.tools.function_tool.FunctionTool.from_function",
        "fastmcp.tools.function_tool.ParsedFunction.from_function", "fastmcp.tools.function_tool.tool",
        "fastmcp.tools.function_parsing.ParsedFunction.from_function",
        "fastmcp.server.providers.local_provider.LocalProvider.add_tool",
        "fastmcp.server.providers.local_provider.local_provider.LocalProvider.add_tool",
        "fastmcp.server.providers.local_provider.LocalProvider.tool",
        "fastmcp.server.providers.local_provider.decorators.tools.ToolDecoratorMixin.tool",
        "fastmcp.server.providers.local_provider.decorators.tools.ToolDecoratorMixin.add_tool",
        "fastmcp.server.providers.aggregate.AggregateProvider.list_tools",
        "fastmcp.server.providers.aggregate.AggregateProvider._list_tools",
    ],
}


def load(wheel, package):
    mods = {}
    with zipfile.ZipFile(wheel) as z:
        for n in z.namelist():
            if n.endswith(".py") and n.startswith(package + "/"):
                mod = n[:-3].replace("/", ".")
                if mod.endswith(".__init__"):
                    mod = mod[: -len(".__init__")]
                text = z.read(n).decode("utf-8")
                try:
                    mods[mod] = (n, text, ast.parse(text))
                except SyntaxError:
                    pass
    return mods


def find(mods, dotted):
    parts = dotted.split(".")
    for cut in range(len(parts) - 1, 0, -1):
        mod = ".".join(parts[:cut])
        if mod in mods:
            node = mods[mod][2]
            for p in parts[cut:]:
                cands = [st for st in getattr(node, "body", []) if
                         isinstance(st, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and st.name == p]
                real = [c for c in cands if not any(
                    (isinstance(d, ast.Name) and d.id == "overload") or (isinstance(d, ast.Attribute) and d.attr == "overload")
                    for d in getattr(c, "decorator_list", []))]
                if not cands:
                    return None, None
                node = (real or cands)[-1]
            return mods[mod], node
    return None, None


class _Strip(ast.NodeTransformer):
    """Drops what cannot change behaviour: docstrings and other string
    statements, type annotations (arguments, returns, annotated
    assignments), `typing.cast` wrappers and `assert_never`-free typing
    imports. Defaults, decorators and code are kept."""

    def visit_arg(self, node):
        node.annotation = None
        return node

    def visit_FunctionDef(self, node):
        node.returns = None
        node.body = [b for b in node.body if not (isinstance(b, ast.Expr) and isinstance(b.value, ast.Constant)
                                                   and isinstance(b.value.value, str))] or [ast.Pass()]
        self.generic_visit(node)
        return node

    visit_AsyncFunctionDef = visit_FunctionDef

    def visit_AnnAssign(self, node):
        if node.value is None:
            return None
        return ast.Assign(targets=[node.target], value=self.visit(node.value), lineno=node.lineno)

    def visit_Call(self, node):
        self.generic_visit(node)
        f = node.func
        if (isinstance(f, ast.Attribute) and f.attr == "cast" or isinstance(f, ast.Name) and f.id == "cast") \
                and len(node.args) == 2:
            return node.args[1]
        return node

    def visit_If(self, node):
        self.generic_visit(node)
        t = node.test
        if (isinstance(t, ast.Name) and t.id == "TYPE_CHECKING") or \
                (isinstance(t, ast.Attribute) and t.attr == "TYPE_CHECKING"):
            return node.orelse or None
        return node


def digest(node):
    node = ast.parse(ast.unparse(node)).body[0]
    if SEMANTIC:
        node = ast.fix_missing_locations(_Strip().visit(node))
    elif node.body and isinstance(node.body[0], ast.Expr) and isinstance(getattr(node.body[0], "value", None), ast.Constant) \
            and isinstance(node.body[0].value.value, str):
        node.body = node.body[1:] or [ast.Pass()]
    return hashlib.sha256(ast.dump(node, include_attributes=False).encode()).hexdigest()[:12]


SEMANTIC = False


def vkey(v):
    return tuple(int(x) for x in v.split("."))


def main(argv):
    global SEMANTIC
    if argv[1:2] == ["--semantic"]:
        SEMANTIC = True
        argv = argv[:1] + argv[2:]
    if argv[1:2] == ["--diff"]:
        rel_path, wheels, lib, name, a, b = argv[2:8]
        rels = {r["version"]: r for r in json.load(open(rel_path))[lib]}
        texts = []
        for v in (a, b):
            mods = load(os.path.join(wheels, rels[v]["wheel"]), lib)
            m, node = find(mods, name)
            if node is not None and SEMANTIC:
                node = ast.fix_missing_locations(_Strip().visit(ast.parse(ast.unparse(node)).body[0]))
                texts.append((ast.unparse(node) + "\n").splitlines(keepends=True))
            else:
                texts.append(ast.get_source_segment(m[1], node).splitlines(keepends=True) if node else [])
        sys.stdout.writelines(difflib.unified_diff(texts[0], texts[1], f"{name}@{a}", f"{name}@{b}"))
        return
    rel_path, wheels = argv[1], argv[2]
    releases = json.load(open(rel_path))
    for lib in argv[3:] or list(FOLLOW):
        rels = sorted(releases[lib], key=lambda r: vkey(r["version"]))
        table = {n: [] for n in FOLLOW[lib]}
        for r in rels:
            mods = load(os.path.join(wheels, r["wheel"]), lib)
            for n in FOLLOW[lib]:
                _, node = find(mods, n)
                table[n].append((r["version"], digest(node) if node is not None else "-"))
        print(f"== {lib} ({len(rels)} releases)")
        for n, seq in table.items():
            groups = []
            for v, h in seq:
                if groups and groups[-1][2] == h:
                    groups[-1][1] = v
                else:
                    groups.append([v, v, h])
            if all(g[2] == "-" for g in groups):
                continue
            text = " | ".join((f"{g[0]}..{g[1]}" if g[0] != g[1] else g[0]) + ("" if g[2] != "-" else " -") for g in groups)
            print(f"{n}: {len(groups)} groups: {text}")


if __name__ == "__main__":
    main(sys.argv)
