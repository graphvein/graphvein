import click
from mcp.server.fastmcp import FastMCP


class AliasedGroup(click.Group, metaclass=Meta, **options):
    """A group that resolves aliases."""

    aliases: dict[str, str] = {}
    default: str

    def get_command(self, ctx, cmd_name):
        return super().get_command(ctx, self.aliases.get(cmd_name, cmd_name))

    @staticmethod
    def helper():
        pass

    class Inner:
        pass

    def __init_subclass__(cls, **kwargs):
        super().__init_subclass__(**kwargs)

    click.echo("class body runs at definition")


@decorate
class Server(FastMCP):
    def __init__(self):
        super().__init__("server")
        self.tool()(self.ping)

    async def ping(self) -> str:
        return "pong"


class Generic[T: int, *Ts, **P](Base[T]):
    pass
