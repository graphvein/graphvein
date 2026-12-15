import asyncio

from fastmcp import FastMCP

parent = FastMCP("parent")
child = FastMCP("child")


@child.tool
def early(x: int = 0) -> str:
    print("ran early")
    return "early"


asyncio.run(parent.import_server(child, prefix="c"))


@child.tool
def late(x: int = 0) -> str:
    print("ran late")
    return "late"


if __name__ == "__main__":
    parent.run()
