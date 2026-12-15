"""Module order: imports where they run, conditional imports, TYPE_CHECKING."""
from __future__ import annotations

import sys
from typing import TYPE_CHECKING

try:
    import click
except ImportError:
    click = None

if TYPE_CHECKING:
    from mcp.server.fastmcp import FastMCP

if sys.version_info >= (3, 11):
    import tomllib
else:
    import tomli as tomllib

if sys.platform == "win32":
    from .windows import commands
elif sys.platform.startswith("linux"):
    from .linux import commands

from .commands import register as do_register

server = FastMCP("demo")


class Registry:
    commands = []
    server.tool()(lambda: "x")

    def add(self, fn):
        self.commands.append(fn)
        return fn


do_register(server)
if __debug__:
    server.run()
server.run(transport="stdio")
late = server.tool()(lambda: "late")
