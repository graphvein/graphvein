from __future__ import annotations

from typing import TYPE_CHECKING

from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")

if TYPE_CHECKING:
    from decimal import Decimal


@mcp.tool()
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool()
def money(x: Decimal) -> str:
    print("ran money")
    return "money"


if __name__ == "__main__":
    mcp.run()
