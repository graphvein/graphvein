"""a function that runs an operation as the returned value"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def _drop():
    op.drop_table("t")


def upgrade():
    return _drop()


def downgrade():
    pass
