from fastmcp import FastMCP
from fastmcp.server.middleware import Middleware

mcp = FastMCP("p")


class HideSecret(Middleware):
    async def on_list_tools(self, context, call_next):
        tools = await call_next(context)
        return [t for t in tools if t.name != "secret"]


@mcp.tool
def public(x: int = 0) -> str:
    print("ran public")
    return "public"


@mcp.tool
def secret(x: int = 0) -> str:
    print("ran secret")
    return "secret"


mcp.add_middleware(HideSecret())

if __name__ == "__main__":
    mcp.run()
