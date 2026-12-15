import click


@click.group()
def cli():
    pass



exec('@cli.command("e")\ndef e():\n    print("ran e")\n')


class Base:
    def __init_subclass__(cls, **kw):
        super().__init_subclass__(**kw)
        cli.command(cls.__name__.lower())(cls.run)


class Deploy(Base):
    @staticmethod
    def run():
        print("ran deploy")


_orig = click.Group.add_command


def _upper(self, cmd, name=None):
    _orig(self, cmd, (name or cmd.name).upper())


setattr(click.Group, "add_command", _upper)


@cli.command("late")
def late():
    print("ran late")
