"""a helper that calls another helper (AL-C6: one level)

Revision ID: ht1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "ht1"
down_revision = None
branch_labels = None
depends_on = None


def _add(table, column):
    op.add_column(table, sa.Column(column, sa.Integer(), nullable=True))


def _twice(table):
    _add(table, "a")
    _add(table, "b")


def upgrade():
    op.create_table("helpertwo_t", sa.Column("id", sa.Integer(), primary_key=True))
    _twice("helpertwo_t")
