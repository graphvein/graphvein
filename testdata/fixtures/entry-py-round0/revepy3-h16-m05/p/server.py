from typing import Annotated

from pydantic import Field

from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool()
def odd(x: Annotated[int, Field(ge="a")] = 1) -> str:
    print("ran odd")
    return "odd"


if __name__ == "__main__":
    mcp.run()
