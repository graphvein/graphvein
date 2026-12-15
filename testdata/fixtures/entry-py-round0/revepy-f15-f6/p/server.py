from fastmcp import FastMCP

parent = FastMCP("parent")
child = FastMCP("child")


@parent.tool(name="c_t")
def local(x: int = 0) -> str:
    print("ran local")
    return "local"


@child.tool
def t(x: int = 0) -> str:
    print("ran t")
    return "t"


parent.mount(child, namespace="c")

if __name__ == "__main__":
    parent.run()
