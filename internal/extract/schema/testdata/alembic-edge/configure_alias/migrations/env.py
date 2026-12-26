from alembic import context
from alembic.context import configure as conf
from edgealias import metadata as target_metadata


def offline():
    context.configure(url="sqlite://")


conf(connection=context.config.attributes["connection"], target_metadata=target_metadata)

context.configure(connection=context.config.attributes["connection"], target_metadata=target_metadata)
with context.begin_transaction():
    context.run_migrations()
