import importlib.util
import sys
import types


def _setup_aliases():
    current = sys.modules[__name__]
    mapping = {
        "p.legacy": "json",
        "p.legacy.tools": "json.decoder",
    }
    for alias, target in mapping.items():
        if alias in sys.modules:
            continue
        if importlib.util.find_spec(target) is None:
            continue
        module = types.ModuleType(alias)
        module.target = target
        sys.modules[alias] = module
        parent = sys.modules.get(alias.rpartition(".")[0])
        if parent is not None:
            setattr(parent, alias.rpartition(".")[2], module)
    current.legacy = sys.modules.get("p.legacy")


_setup_aliases()
