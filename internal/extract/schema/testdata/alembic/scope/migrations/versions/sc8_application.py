"""a condition that calls the application's own code (AL-A3, pending the
developer), then the statements after the block that may end upgrade()

Revision ID: sc8
Revises: sc7
"""
from alembic import op
import sqlalchemy as sa

from scopeapp.settings import is_production

revision = "sc8"
down_revision = "sc7"
branch_labels = None
depends_on = None


def upgrade():
    if is_production():
        return
    op.add_column("a", sa.Column("x3", sa.Integer(), nullable=True))


def downgrade():
    pass
