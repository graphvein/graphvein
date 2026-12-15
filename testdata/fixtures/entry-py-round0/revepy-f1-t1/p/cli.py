import typer

app = typer.Typer()


@app.command()
def first():
    print("ran first")


def second():
    print("ran second")


app.command()(second)

if __name__ == "__main__":
    app()
