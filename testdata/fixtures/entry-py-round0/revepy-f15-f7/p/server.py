from fastmcp import FastMCP

parent = FastMCP("parent", include_tags={"public"})
child = FastMCP("child")


@parent.tool(tags={"public"})
def own(x: int = 0) -> str:
    print("ran own")
    return "own"


@child.tool
def t(x: int = 0) -> str:
    print("ran t")
    return "t"


parent.mount(child, prefix="c")

if __name__ == "__main__":
    parent.run()
