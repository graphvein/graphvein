from alembic import context
context.configure(url="postgresql://svc:{{P:alembic-env}}@db/app")
