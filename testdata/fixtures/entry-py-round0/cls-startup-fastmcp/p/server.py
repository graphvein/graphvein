from fastmcp import FastMCP

mcp = FastMCP("p", on_duplicate="error")


@mcp.tool(name="x")
def one(x: int = 0) -> str:
    print("ran one")
    return "one"


@mcp.tool(name="x")
def two(x: int = 0) -> str:
    print("ran two")
    return "two"


if __name__ == "__main__":
    mcp.run()
