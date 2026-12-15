from mcp.server.mcpserver import MCPServer

mcp = MCPServer("p")


@mcp.tool()
def a(x: int = 0) -> str:
    print("ran a")
    return "a"


@mcp.tool()
def c(x: int = 0) -> str:
    print("ran c")
    return "c"



def b(x: int = 0) -> str:
    print("ran b")
    return "b"


mcp.add_tool(b)
mcp.remove_tool("c")


if __name__ == "__main__":
    mcp.run()
