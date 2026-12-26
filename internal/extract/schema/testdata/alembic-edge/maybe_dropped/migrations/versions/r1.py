"""a drop under a condition the pass does not decide"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


import os


def upgrade():
    if os.environ.get("EDGE_UNSET") is None:
        op.drop_table("m")
        op.drop_table("n")


def downgrade():
    pass
