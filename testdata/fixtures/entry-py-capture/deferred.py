import asyncio
import atexit
import signal
import threading

from fastmcp import FastMCP

mcp = FastMCP("deferred")


async def serve():
    await mcp.run_async()
    async with lifespan(mcp) as state:
        async for event in state.events():
            await handle(event)
    task = asyncio.create_task(register_later())
    await task


def produce():
    yield mcp.tool()(first)
    yield from others()


def later():
    mcp.tool()(late_tool)


threading.Thread(target=later).start()
atexit.register(later)
signal.signal(signal.SIGTERM, lambda signum, frame: later())
loop = asyncio.get_event_loop()
loop.call_soon(later)
produce()
asyncio.run(serve())
