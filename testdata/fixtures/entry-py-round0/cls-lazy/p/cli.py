import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


@cli.command("b")
def b():
    print("ran b")


@cli.command("c")
def c():
    print("ran c")


@cli.command("d")
def d():
    print("ran d")


@cli.command("e")
def e():
    print("ran e")


@cli.command("f")
def f():
    print("ran f")


@cli.command("g")
def g():
    print("ran g")


@cli.command("h")
def h():
    print("ran h")


@cli.command("i")
def i():
    print("ran i")



DEBUG = False
DEBUG and cli.commands.pop("a")
DEBUG or cli.commands.pop("b")
cli.commands.pop("c") if DEBUG else None
gen = (cli.commands.pop(n) for n in ["e"])
later = lambda: cli.commands.pop("g")  # noqa: E731
[cli.commands.pop(n) for n in ["d"]]


def f(x=cli.commands.pop("f")):
    return x


def i() -> cli.commands.pop("i"):
    return None


if (y := cli.commands.pop("h")) is not None:
    pass

match DEBUG:
    case False if not DEBUG:
        pass
    case _ if cli.commands.pop("a"):
        pass
