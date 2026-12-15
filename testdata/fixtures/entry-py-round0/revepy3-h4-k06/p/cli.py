import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")



class App:
    def run(self):
        cli()


App().run()


@cli.command("late")
def late():
    print("ran late")
