"""right"""
from alembic import op
import sqlalchemy as sa

revision = "rb"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("u", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("b", sa.Integer()), if_not_exists=True)
    op.create_index("ix_w", "t", ["id"], unique=True, if_not_exists=True)


def downgrade():
    pass
