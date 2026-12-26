"""a condition calling the application's own code (AL-A3)

Revision ID: c2
Revises: c1
"""
from alembic import op
import sqlalchemy as sa

from formsapp.config import enabled

revision = "c2"
down_revision = 'c1'
branch_labels = None
depends_on = None


def upgrade():
    if enabled():
        return
    op.add_column("q2", sa.Column("late", sa.Integer(), nullable=True))


def downgrade():
    pass
