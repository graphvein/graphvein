from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


def early() -> str:
    print("ran early")
    return "early"


mcp.tool(name="x")(early)


@mcp.tool(name="x")
def late() -> str:
    print("ran late")
    return "late"


if __name__ == "__main__":
    mcp.run()
