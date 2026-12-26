"""renames under a condition the pass does not decide"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


import os


def upgrade():
    if os.environ.get("EDGE_UNSET") is None:
        op.rename_table("p1", "px")
        op.alter_column("p2", "id", new_column_name="pk", existing_type=sa.Integer())


def downgrade():
    pass
