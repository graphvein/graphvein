import sys

import click


@click.group()
def cli():
    pass


def never_called():
    cli.add_command(hidden)


try:
    from .fast import command as fast_command
except ImportError:
    from .slow import command as fast_command

if sys.version_info < (3, 0):
    cli.add_command(legacy)

if False:
    cli.add_command(disabled)
elif 0:
    cli.add_command(zero)
else:
    cli.add_command(enabled)

while False:
    cli.add_command(loop_never)


def exits_early():
    sys.exit(2)
    cli.add_command(after_exit)


def raises_early():
    raise SystemExit
    cli.add_command(after_raise)


def returns_early():
    return
    cli.add_command(after_return)


cli()
cli.add_command(after_main)
while True:
    pass
cli.add_command(after_loop)
