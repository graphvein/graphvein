from contextlib import asynccontextmanager

from mcp.server.fastmcp import FastMCP



@asynccontextmanager
async def lifespan(server):
    server.remove_tool("x")
    yield {}


mcp = FastMCP("p", lifespan=lifespan)


@mcp.tool(name="x")
def x_tool(x: int = 0) -> str:
    print("ran x_tool")
    return "x_tool"


@mcp.tool()
def y(x: int = 0) -> str:
    print("ran y")
    return "y"


if __name__ == "__main__":
    mcp.run()
