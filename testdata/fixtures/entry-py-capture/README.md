# entry-py-capture

Golden fixtures of the Python entry point capture (T104, `facts.PyEntry`,
`internal/lang/python/entry.go`): each `*.py` file is parsed and extracted
as the indexer does it, and its payload is compared with
`<file>.golden.json` (`TestEntryCapturePy`; `-update` rewrites them).
The files are captured, never run; every program was written for this
directory.

| file | what it covers |
|---|---|
| `flow.py` | statements and control flow: if/elif/else, for and while with else, break, continue, try/except/else/finally, with, match with guards and an irrefutable case, a raise with a cause, assert, del, global, nonlocal, a `__main__` guard |
| `lazy.py` | lazily evaluated operands and late evaluation: and/or, conditional expressions, comparison chains, comprehensions, generator expressions, walrus, defaults, decorators, annotations, lambda defaults, literals that decide, type aliases and type parameters, match guards, assert messages, except types |
| `order.py` | module order: future import, imports in try/except, TYPE_CHECKING, version and platform branches, relative imports, a class body that registers, code after the serve call |
| `deferred.py` | work that may never run: threads, atexit, signal handlers, loop callbacks, coroutines, async with and async for, generators |
| `dead.py` | registrations no run makes: a never-called function, fallback imports, literal branches, code after sys.exit, raise and return, after the parse call and after `while True:` |
| `startup.py` | startup check call sites of click, typer and the MCP SDK |
| `dynamic.py` | the dynamic forms the capture marks (exec, eval, getattr, namespaces, sys.modules, importlib, frames, gc, 3-argument type, `__dict__`, `__path__`, module `__getattr__`) |
| `ident.py` | identifier and literal forms: NFKC names, soft keywords as names, `__all__`, star and relative imports, class scope and private names, string, f-string, t-string and bytes literals |
| `imports.py` | module forms and the import gate (submodules, aliases, relative re-exports, imports inside a function, dynamic imports) |
| `classes.py` | class statements: bases, metaclass and keyword splats, decorators, members, nested classes, type parameters |
| `matching.py` | matching modes: custom group classes, token normalisation, aliases, a single typer command, chain |
| `inputs.py` | process inputs: argv writes, environment reads, fixed argument vectors, standalone mode |
| `lite.py`, `constants.py` | lite records of files that pass no gate |
| `guard.py`, `script.py`, `pkg/__main__.py`, `vendored/` | the script gates and a relative import of a vendored copy (`vendored/vendor/click` is a two-line stand-in, no click code) |
| `error.py`, `py2.py`, `barry.py` | rejected files: a parse error, Python 2 statements, `barry_as_FLUFL` |
