import click
import typer
from mcp.server.fastmcp import FastMCP


@click.group(chain=True, invoke_without_command=True, context_settings={"token_normalize_func": str.lower})
@click.option("--count", type=int, default=1, show_default=True)
@click.pass_context
def cli(ctx, count):
    ctx.obj = count


@cli.command("run", help="Run it", hidden=False)
@click.argument("target", nargs=-1)
def run_command(target):
    click.echo(target)


cli.add_command(run_command, name="go")
app = typer.Typer(no_args_is_help=True, name="tool")
app.add_typer(typer.Typer(), name="sub")


@app.callback(invoke_without_command=True)
def main(verbose: bool = typer.Option(False, "--verbose", "-v")):
    pass


server = FastMCP("startup", instructions="x")


@server.tool(name="add", description="Add numbers")
def add(a: int, b: int = 2) -> int:
    return a + b


server.add_tool(add, name="plus")
server.remove_tool("plus")
cli(standalone_mode=False, args=["run", "x"])
