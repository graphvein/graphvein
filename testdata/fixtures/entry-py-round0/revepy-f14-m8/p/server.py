from mcp.server.fastmcp import FastMCP
from mcp.server.fastmcp.tools import Tool


def early() -> str:
    print("ran early")
    return "early"


mcp = FastMCP("p", tools=[Tool.from_function(early, name="x")])


@mcp.tool(name="x")
def late() -> str:
    print("ran late")
    return "late"


if __name__ == "__main__":
    mcp.run()
