from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool
def odd(self, x: int = 0) -> str:
    print("ran odd")
    return "odd"


if __name__ == "__main__":
    mcp.run()
