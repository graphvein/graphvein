from alembic import context

from app import models

target_metadata = models.db.metadata


def run_migrations_online():
    context.configure(connection=context.config.attributes["connection"], target_metadata=target_metadata)
    with context.begin_transaction():
        context.run_migrations()


run_migrations_online()
