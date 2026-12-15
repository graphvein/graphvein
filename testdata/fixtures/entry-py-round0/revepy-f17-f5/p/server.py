from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def hidden_later(x: int = 0) -> str:
    print("ran hidden_later")
    return "hidden_later"


@mcp.tool
def visible(x: int = 0) -> str:
    print("ran visible")
    return "visible"


hidden_later.disable()


if __name__ == "__main__":
    mcp.run()
