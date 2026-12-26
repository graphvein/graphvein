"""a helper with a default parameter (AL-C6)

Revision ID: hd1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "hd1"
down_revision = None
branch_labels = None
depends_on = None


def _add(table, column="c"):
    op.add_column(table, sa.Column(column, sa.Integer(), nullable=True))


def upgrade():
    op.create_table("helperdefault_t", sa.Column("id", sa.Integer(), primary_key=True))
    _add("helperdefault_t")
