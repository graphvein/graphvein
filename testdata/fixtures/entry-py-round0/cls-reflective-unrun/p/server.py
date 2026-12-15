import sys

from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


async def load(name):
    # Never awaited by the program: the namespace forms below never run.
    if name in sys.modules:
        del sys.modules[name]
    sys.modules[name] = None


@mcp.tool()
def a() -> str:
    print("ran a")
    return "a"


if __name__ == "__main__":
    mcp.run()
