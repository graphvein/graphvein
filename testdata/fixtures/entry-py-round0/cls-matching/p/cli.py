import click


@click.group(context_settings={"token_normalize_func": str.lower})
def cli():
    pass


@cli.command("x")
def x():
    print("ran x")


class AliasedGroup(click.Group):
    def get_command(self, ctx, cmd_name):
        rv = super().get_command(ctx, cmd_name)
        if rv is not None:
            return rv
        matches = [n for n in self.list_commands(ctx) if n.startswith(cmd_name)]
        return super().get_command(ctx, matches[0]) if len(matches) == 1 else None

    def resolve_command(self, ctx, args):
        _, cmd, args = super().resolve_command(ctx, args)
        return cmd.name, cmd, args


@click.group(cls=AliasedGroup)
def aliased():
    pass


@aliased.command()
def status():
    print("ran status")
