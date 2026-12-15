import asyncio
from functools import wraps

import typer

app = typer.Typer()


def unrun(f):
    @wraps(f)
    def wrapper(*args, **kwargs):
        return f(*args, **kwargs)

    return wrapper


@app.command()
@unrun
async def third() -> None:
    await asyncio.sleep(0)
    print("ran third")


@app.command()
async def fourth() -> None:
    print("ran fourth")


@app.command()
def fifth() -> None:
    print("ran fifth")
