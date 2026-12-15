import os

import typer

# A step that may end the program before the command is registered (the
# runtime audit classes os.chdir may-raise): if it raised, nothing would
# be parsed.
os.chdir(".")

app = typer.Typer()


@app.command()
def only(count: int = 1) -> None:
    print("ran only")
