from mcp.server.fastmcp import FastMCP

mcp = FastMCP("shop")


@mcp.tool()
def lookup(api_key: str = "{{P:mcp-py-default}}", url: str = "https://svc:{{P:mcp-py-url}}@h.example.net") -> str:
    """Looks up at https://svc:{{P:mcp-py-description}}@h.example.net."""
    return url


if __name__ == "__main__":
    mcp.run()
