import click
import typer


class CaseInsensitive(click.Group):
    def get_command(self, ctx, name):
        return click.Group.get_command(self, ctx, name.lower())


@click.group(cls=CaseInsensitive, context_settings=dict(token_normalize_func=lambda x: x.lower()))
def cli():
    pass


@cli.command(name="Build", aliases=["b"])
def build():
    pass


app = typer.Typer()


@app.command()
def only():
    pass


chain = click.Group(chain=True)
chain.add_command(build)
