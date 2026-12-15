from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def t(x: int = 0) -> str:
    print("ran t")
    return "t"


if __name__ == "__main__":
    mcp.run()
