from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")
_events = []


def _tracked(fn):
    """Records each call (an inlined helper with code around the call)."""
    import functools
    import time

    @functools.wraps(fn)
    async def wrapper(*args, **kwargs):
        t0 = time.monotonic()
        try:
            result = await fn(*args, **kwargs)
        except Exception as exc:
            _events.append((fn.__name__, False, type(exc).__name__))
            raise
        _events.append((fn.__name__, True, time.monotonic() - t0))
        return result

    return wrapper


@mcp.tool()
@_tracked
async def login(username: str, password: str = "") -> str:
    print("ran login")
    return "login"


@mcp.tool()
@_tracked
async def list_flows(query: str = "") -> str:
    print("ran list_flows")
    return "list_flows"
