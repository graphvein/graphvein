from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool(name="x")
def x_tool(x: int = 0) -> str:
    print("ran x_tool")
    return "x_tool"


import p.plug  # noqa: E402,F401


if __name__ == "__main__":
    mcp.run()
