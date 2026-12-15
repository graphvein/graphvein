from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool
def spread(*args: int) -> str:
    print("ran spread")
    return "spread"


if __name__ == "__main__":
    mcp.run()
