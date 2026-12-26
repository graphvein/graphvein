"""the next revision runs on the same connection: the setting still holds

Revision ID: p3
Revises: p2
"""
from alembic import op
import sqlalchemy as sa

revision = "p3"
down_revision = "p2"
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("c", sa.Column("id", sa.Integer(), primary_key=True))
    op.add_column("a", sa.Column("x", sa.Integer(), nullable=True))


def downgrade():
    pass
