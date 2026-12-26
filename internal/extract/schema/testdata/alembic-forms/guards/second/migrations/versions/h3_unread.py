"""helpers the pass does not read

Revision ID: h3
Revises:
"""
from alembic import op
import sqlalchemy as sa

from helpers import checks

revision = "h3"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("member", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("name", sa.String(40), nullable=True))
    op.create_table("journal", sa.Column("id", sa.Integer(), primary_key=True))
    conn = op.get_bind()
    if not checks.index_exists("member", "ix_member_name", conn):
        op.create_index("ix_member_name", "member", ["name"])
    if not checks.table_exists_default("journal"):
        op.drop_table("journal")
