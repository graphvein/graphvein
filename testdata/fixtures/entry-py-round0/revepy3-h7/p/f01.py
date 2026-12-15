from fastmcp import FastMCP
from fastmcp.dependencies import CurrentFastMCP

mcp = FastMCP("p")



@mcp.tool
def drop(srv=CurrentFastMCP()) -> str:
    print("ran drop")
    srv.disable(names={"x"})
    return "ok"


@mcp.tool(name="x")
def x_tool(x: int = 0) -> str:
    print("ran x_tool")
    return "x_tool"


if __name__ == "__main__":
    mcp.run()
