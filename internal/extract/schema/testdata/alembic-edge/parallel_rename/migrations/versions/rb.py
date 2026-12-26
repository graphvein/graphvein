"""right"""
from alembic import op
import sqlalchemy as sa

revision = "rb"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.drop_column("t", "a")


def downgrade():
    pass
