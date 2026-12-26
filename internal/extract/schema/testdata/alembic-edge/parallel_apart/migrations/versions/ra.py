"""left"""
from alembic import op
import sqlalchemy as sa

revision = "ra"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("t", sa.Column("left", sa.Integer()))
    op.create_index("ix_t_left", "t", ["left"])


def downgrade():
    pass
