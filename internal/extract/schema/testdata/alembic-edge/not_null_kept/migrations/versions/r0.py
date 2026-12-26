"""the tables before it"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("a", sa.Integer(), nullable=False), sa.Column("b", sa.String(10), nullable=False), sa.Column("c", sa.Integer(), nullable=False), sa.Column("d", sa.String(10), nullable=False))


def downgrade():
    pass
