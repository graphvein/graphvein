import asyncio
from functools import wraps

import typer

app = typer.Typer()


def typer_async(f):  # an inlined helper: functools.wraps around asyncio.run
    @wraps(f)
    def wrapper(*args, **kwargs):
        return asyncio.run(f(*args, **kwargs))

    return wrapper


@app.command()
@typer_async
async def backfill(batch_size: int = typer.Option(500, help="Rows per batch"), dry_run: bool = False) -> None:
    await asyncio.sleep(0)
    print("ran backfill")


@app.command()
def plain(name: str = "x") -> None:
    print("ran plain")
