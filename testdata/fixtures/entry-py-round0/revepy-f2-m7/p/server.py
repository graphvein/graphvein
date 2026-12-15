from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


try:
    import p_optional_dependency_missing  # noqa: F401

    @mcp.tool(name="x")
    def optional() -> str:
        print("ran optional")
        return "optional"
except ImportError:
    pass


@mcp.tool(name="x")
def always() -> str:
    print("ran always")
    return "always"


if __name__ == "__main__":
    mcp.run()
