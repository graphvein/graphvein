"""forms the pass does not apply (never run by the oracle)

Revision ID: u1
Revises:
"""
from alembic import op
import sqlalchemy as sa
from app import helpers

revision = "u1"
down_revision = None


def upgrade():
    op.create_table("kept", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("schema_versions", sa.Column("version_num", sa.String(32), nullable=False))
    op.bulk_insert(sa.table("kept", sa.column("id")), [{"id": 1}])
    for name in helpers.NAMES:
        op.add_column("kept", sa.Column(name, sa.Integer()))
    op.execute(sa.text("CREATE INDEX ix_kept_id ON kept (id)"))
