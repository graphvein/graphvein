from fastmcp import FastMCP
from fastmcp.server.dependencies import get_server

mcp = FastMCP("p")



@mcp.tool
def drop() -> str:
    print("ran drop")
    get_server().disable(names={"x"})
    return "ok"


@mcp.tool(name="x")
def x_tool(x: int = 0) -> str:
    print("ran x_tool")
    return "x_tool"


if __name__ == "__main__":
    mcp.run()
