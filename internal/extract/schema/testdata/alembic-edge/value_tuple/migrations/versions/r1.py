"""an operation inside a tuple"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    done = (op.drop_table("t"), 1)


def downgrade():
    pass
