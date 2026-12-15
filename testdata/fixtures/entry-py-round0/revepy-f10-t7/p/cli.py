import typer

app = typer.Typer()
users = typer.Typer()


@app.callback()
def main():
    print("ran main")



@users.callback()
def users_group():
    print("ran users_group")


@users.command()
def create():
    print("ran create")


@users.command()
def delete():
    print("ran delete")


app.add_typer(users)
