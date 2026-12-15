from typing import Annotated

from pydantic import Field

from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool
def odd(x: Annotated[str, Field(min_length="x")] = "a") -> str:
    print("ran odd")
    return "odd"


if __name__ == "__main__":
    mcp.run()
