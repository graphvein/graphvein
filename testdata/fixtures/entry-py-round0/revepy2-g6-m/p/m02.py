import anyio

from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def a(x: int = 0) -> str:
    print("ran a")
    return "a"



async def main():
    await mcp.run_stdio_async()


if __name__ == "__main__":
    anyio.run(main)


@mcp.tool()
def late(x: int = 0) -> str:
    print("ran late")
    return "late"
