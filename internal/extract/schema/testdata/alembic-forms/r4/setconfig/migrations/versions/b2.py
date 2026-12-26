"""set_config of search_path in a SELECT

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
    op.execute("SELECT set_config('search_path', 'other', false)")
    op.add_column("p2", sa.Column("late", sa.Integer(), nullable=True))


def downgrade():
    pass
