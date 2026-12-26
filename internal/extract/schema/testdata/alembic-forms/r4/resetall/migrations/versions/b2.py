"""RESET ALL restores search_path

Revision ID: b2
Revises: b1
"""
from alembic import op
import sqlalchemy as sa

revision = "b2"
down_revision = 'b1'
branch_labels = None
depends_on = None


def upgrade():
    op.execute("RESET ALL")
    op.add_column("p2", sa.Column("late", sa.Integer(), nullable=True))


def downgrade():
    pass
