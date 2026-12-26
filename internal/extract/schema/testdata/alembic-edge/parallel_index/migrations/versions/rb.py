"""right"""
from alembic import op
import sqlalchemy as sa

revision = "rb"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.create_index("ix_shared", "q", ["id"], if_not_exists=True)


def downgrade():
    pass
