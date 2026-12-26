"""an operation as the returned value"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    return op.drop_table("t")


def downgrade():
    pass
