from alembic import context
from edgeopen import build

target_metadata = build()

context.configure(connection=context.config.attributes["connection"], target_metadata=target_metadata)
with context.begin_transaction():
    context.run_migrations()
