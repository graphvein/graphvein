from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def bare(x: int = 0) -> str:
    print("ran bare")
    return "bare"


if __name__ == "__main__":
    mcp.run()
