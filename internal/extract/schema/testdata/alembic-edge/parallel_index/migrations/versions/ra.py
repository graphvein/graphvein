"""left"""
from alembic import op
import sqlalchemy as sa

revision = "ra"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.create_index("ix_shared", "p", ["id"], if_not_exists=True)


def downgrade():
    pass
