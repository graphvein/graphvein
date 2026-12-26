"""a table

Revision ID: u1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "u1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("a", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
