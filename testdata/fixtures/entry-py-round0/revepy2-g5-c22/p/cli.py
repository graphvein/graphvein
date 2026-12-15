import click


@click.group()
def cli():
    pass



def hide(c):
    c.hidden = True
    return c


@hide
@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def second():
    print("ran second")
