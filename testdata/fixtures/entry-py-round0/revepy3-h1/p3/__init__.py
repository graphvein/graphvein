import pkgutil

import p3.cli  # noqa: F401

pkgutil.resolve_name("p3.cli:cli").commands.pop("x")
