"""early returns behind guard helpers

Revision ID: g4
Revises: g3
"""
from alembic import op
import sqlalchemy as sa

from guardhelp import migration

revision = "g4"
down_revision = "g3"
branch_labels = None
depends_on = None

TABLE_NAME = "author"
COLUMN_NAME = "bio"


def upgrade():
    conn = op.get_bind()
    if not migration.table_exists(TABLE_NAME, conn):
        return
    if migration.column_exists(TABLE_NAME, COLUMN_NAME, conn):
        return
    op.add_column(TABLE_NAME, sa.Column(COLUMN_NAME, sa.Text(), nullable=True))
    if migration.table_exists("post", conn):
        return
    op.create_table("never_created", sa.Column("id", sa.Integer(), primary_key=True))
