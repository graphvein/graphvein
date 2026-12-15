from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool(name="x", version="2")
def newer() -> str:
    print("ran newer")
    return "newer"


@mcp.tool(name="x", version="1")
def older() -> str:
    print("ran older")
    return "older"


if __name__ == "__main__":
    mcp.run()
