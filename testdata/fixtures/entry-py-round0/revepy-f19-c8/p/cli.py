import click


@click.group()
def cli():
    pass


@cli.command("x")
def decorated():
    print("ran decorated")



def made():
    print("ran made")


def make_command():
    return click.Command("x", callback=made)


cli.add_command(make_command())
