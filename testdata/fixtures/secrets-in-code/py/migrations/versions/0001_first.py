import sqlalchemy as sa
from alembic import op

revision = "0001"
down_revision = None


def upgrade():
    op.create_table(
        "accounts",
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("password", sa.String(), server_default="{{P:alembic-secret-column}}"),
        sa.Column("callback", sa.String(), server_default="https://svc:{{P:alembic-default}}@h.example.net", comment="see https://svc:{{P:alembic-comment}}@h.example.net"),
    )
    op.execute("INSERT INTO accounts VALUES (1, 'x', 'https://svc:{{P:alembic-execute}}@h.example.net')")
    op.execute("CREATE USER bob WITH PASSWORD '{{P:alembic-user}}'")
