from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def t(x: int = 0) -> str:
    print("ran t")
    return "t"


@mcp.tool
def u(x: int = 0) -> str:
    print("ran u")
    return "u"


t.disable()


if __name__ == "__main__":
    mcp.run()
