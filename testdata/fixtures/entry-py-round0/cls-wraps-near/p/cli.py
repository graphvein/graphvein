from functools import wraps

import typer

app = typer.Typer()


def with_default(f):
    @wraps(f)
    def wrapper(*args, **kwargs):
        kwargs.setdefault("name", "fixed")
        return f(*args, **kwargs)

    return wrapper


def no_wraps(f):
    def wrapper(*args, **kwargs):
        return f(*args, **kwargs)

    return wrapper


@app.command()
@with_default
def first(name: str = "x") -> None:
    print("ran first")


@app.command()
@no_wraps
def second() -> None:
    print("ran second")


@app.command()
def fifth() -> None:
    print("ran fifth")
