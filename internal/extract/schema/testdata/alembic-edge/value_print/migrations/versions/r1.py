"""an operation as an argument of print"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    print(op.drop_table("t"))


def downgrade():
    pass
