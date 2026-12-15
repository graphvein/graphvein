import typer

app = typer.Typer()
users = typer.Typer()


@app.callback()
def main():
    print("ran main")



def rename(f):
    f.__name__ = "accounts"
    return f


@rename
@users.callback()
def users_group():
    print("ran users_group")


@users.command()
def create():
    print("ran create")


app.add_typer(users)
