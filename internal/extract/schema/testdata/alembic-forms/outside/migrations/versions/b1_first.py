"""a root revision that alters tables made by create_all and stamp

Revision ID: b1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "b1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("queries", sa.Column("is_draft", sa.Boolean(), nullable=True))
    op.create_table("note", sa.Column("id", sa.Integer(), primary_key=True))
