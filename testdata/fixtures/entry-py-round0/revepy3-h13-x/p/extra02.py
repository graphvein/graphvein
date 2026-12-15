from mcp.server.fastmcp import FastMCP

other = FastMCP("other")


@other.tool()
def broken(_secret: int = 0) -> str:
    print("ran broken")
    return "broken"
