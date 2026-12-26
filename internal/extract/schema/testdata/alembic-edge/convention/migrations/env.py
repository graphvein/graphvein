from alembic import context
from edgemodels import metadata as target_metadata

context.configure(connection=context.config.attributes["connection"], target_metadata=target_metadata)
with context.begin_transaction():
    context.run_migrations()
