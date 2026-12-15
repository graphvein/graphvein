import asyncio
import atexit
import signal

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



atexit.register(lambda: cli.commands.pop("a"))
signal.signal(signal.SIGUSR1, lambda *_: cli.commands.pop("b"))


async def drop_c():
    cli.commands.pop("c")


coro = drop_c()
coro.close()


@cli.result_callback()
def after(*_args, **_kw):
    cli.commands.pop("d", None)


def gen():
    cli.commands.pop("e")
    yield


gen()
