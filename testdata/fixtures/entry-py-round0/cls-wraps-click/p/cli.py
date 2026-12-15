import functools

import click


def passthrough(f):
    @functools.wraps(f)
    def wrapper(*args, **kwargs):
        return f(*args, **kwargs)

    return wrapper


@click.group()
def cli():
    pass


@cli.command()
@passthrough
@click.option("--count", default=1, type=int)
def sync_items(count):
    print("ran sync_items")


@cli.command("other")
@passthrough
def other():
    print("ran other")
