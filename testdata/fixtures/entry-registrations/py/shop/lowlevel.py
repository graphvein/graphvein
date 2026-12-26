from mcp.server.lowlevel import Server

server = Server("shop")


@server.list_tools()
async def list_tools():
    return []
