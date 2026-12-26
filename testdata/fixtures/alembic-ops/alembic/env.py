from alembic import context

config = context.config


def run_migrations_online():
    connectable = config.attributes["connection"]
    context.configure(connection=connectable, target_metadata=None)
    with context.begin_transaction():
        context.run_migrations()


run_migrations_online()
