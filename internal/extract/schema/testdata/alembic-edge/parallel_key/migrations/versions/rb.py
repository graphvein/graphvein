"""right"""
from alembic import op
import sqlalchemy as sa

revision = "rb"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.alter_column("t", "d", new_column_name="a", existing_type=sa.Integer())
    op.alter_column("t", "b", new_column_name="d", existing_type=sa.Integer())


def downgrade():
    pass
