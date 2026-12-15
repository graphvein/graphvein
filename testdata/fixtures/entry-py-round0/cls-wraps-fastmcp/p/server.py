from functools import wraps

from fastmcp import FastMCP

mcp = FastMCP("p")


def logged(fn):
    @wraps(fn)
    async def wrapper(*args, **kwargs):
        return await fn(*args, **kwargs)

    return wrapper


@mcp.tool
@logged
async def search(term: str) -> str:
    print("ran search")
    return "search"
