"""a table"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("a", sa.Integer()), sa.Column("b", sa.Integer()), sa.Column("d", sa.Integer()))
    op.create_table("only", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
