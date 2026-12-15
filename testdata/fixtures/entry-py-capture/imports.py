import os.path
import a.b.c as abc, d
from fastmcp.tools import Tool
from mcp import types as mcp_types
from . import typer
from .compat import click as compat_click
from .. import sibling
from ...deep.mod import *


def load():
    import json
    from mcp.server import Server
    module = __import__("click")
    other = importlib.import_module(name)
    return json, Server, module, other
