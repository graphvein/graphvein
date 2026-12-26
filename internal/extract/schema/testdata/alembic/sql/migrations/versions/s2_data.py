"""data statements after a trigger whose function runs no DDL

Revision ID: s2
Revises: s1
"""
from alembic import op
import sqlalchemy as sa

revision = "s2"
down_revision = "s1"
branch_labels = None
depends_on = None


def upgrade():
    op.execute("UPDATE account SET email = lower(email)")
    op.bulk_insert(sa.table("account", sa.column("id"), sa.column("email")), [{"id": 2, "email": "b@example.com"}])
    op.create_table("audit", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("note", sa.Text(), nullable=True))


def downgrade():
    pass
