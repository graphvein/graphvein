"""a later revision

Revision ID: b2
Revises: b1
"""
from alembic import op
import sqlalchemy as sa

revision = "b2"
down_revision = "b1"
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("note", sa.Column("body", sa.Text(), nullable=True))
