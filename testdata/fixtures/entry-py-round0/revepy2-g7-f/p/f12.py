from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool(output_schema={"type": "string"})
def s(x: int = 0) -> str:
    print("ran s")
    return "s"


if __name__ == "__main__":
    mcp.run()
