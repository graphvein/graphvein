from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def a(x: int = 0) -> str:
    print("ran a")
    return "a"



class App:
    def run(self):
        mcp.run()


App().run()


@mcp.tool()
def late(x: int = 0) -> str:
    print("ran late")
    return "late"
