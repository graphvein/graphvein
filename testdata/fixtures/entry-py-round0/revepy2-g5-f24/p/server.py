from fastmcp import FastMCP

mcp = FastMCP("p")



def hide(t):
    t.disable()
    return t


@hide
@mcp.tool
def secret(x: int = 0) -> str:
    print("ran secret")
    return "secret"


@mcp.tool
def visible(x: int = 0) -> str:
    print("ran visible")
    return "visible"


if __name__ == "__main__":
    mcp.run()
