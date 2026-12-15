from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def a() -> str:
    print("ran a")
    return "a"


app = mcp.http_app()

if __name__ == "__main__":
    mcp.run()
