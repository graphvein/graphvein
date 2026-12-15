from p.server import mcp


@mcp.tool()
def x() -> str:
    print("ran x")
    return "x"
