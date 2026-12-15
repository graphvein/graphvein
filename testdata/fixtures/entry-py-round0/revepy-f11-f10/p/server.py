from fastmcp import FastMCP

parent = FastMCP("parent")
child = FastMCP("child")


@child.tool
def t(x: int = 0) -> str:
    print("ran t")
    return "t"


parent.mount(child, "c")

if __name__ == "__main__":
    parent.run()
