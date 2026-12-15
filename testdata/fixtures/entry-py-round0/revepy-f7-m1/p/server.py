from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool()
def broken(_secret: int = 0) -> str:
    print("ran broken")
    return "broken"


if __name__ == "__main__":
    mcp.run()
