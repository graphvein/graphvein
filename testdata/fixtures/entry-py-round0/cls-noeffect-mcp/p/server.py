from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def a() -> str:
    print("ran a")
    return "a"


app = mcp.streamable_http_app()

if __name__ == "__main__":
    mcp.run()
