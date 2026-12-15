import importlib.abc
import importlib.machinery
import sys


class _CompatFinder(importlib.abc.MetaPathFinder):
    _PREFIX = "p.compat"

    def find_spec(self, fullname, path=None, target=None):
        if fullname != self._PREFIX and not fullname.startswith(self._PREFIX + "."):
            return None
        return importlib.machinery.ModuleSpec(fullname, None)


if not any(isinstance(f, _CompatFinder) for f in sys.meta_path):
    sys.meta_path.insert(0, _CompatFinder())
