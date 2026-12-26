"""left"""
from alembic import op
import sqlalchemy as sa

revision = "ra"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("u", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("a", sa.Integer()), if_not_exists=True)
    op.create_index("ix_w", "t", ["id"], if_not_exists=True)
    op.add_column("alone", sa.Column("x", sa.Integer()))


def downgrade():
    pass
