from alembic import context
from functools import partial

from edgepartial import metadata as target_metadata

setup = partial(context.configure, target_metadata=target_metadata)

context.configure(connection=context.config.attributes["connection"], target_metadata=target_metadata)
with context.begin_transaction():
    context.run_migrations()
