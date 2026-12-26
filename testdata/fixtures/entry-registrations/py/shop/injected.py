from fastmcp import FastMCP


def register(server: FastMCP, other):
    @server.tool()
    def ship_order(number: int) -> str:
        return str(number)

    @other.tool()
    def not_counted(number: int) -> str:
        return str(number)
