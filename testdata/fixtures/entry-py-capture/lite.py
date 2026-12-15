import os
import sys


def helper(registry, name):
    registry.add_command(make(name))
    if not name:
        sys.exit(1)
    return registry


def raises():
    raise RuntimeError("no")


async def background(loop):
    await loop.create_task(work())


settings.commands.append(helper)
CONFIG = os.environ.get("CONFIG")
