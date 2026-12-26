"""a method changes the list a guard reads"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    names = sa.inspect(op.get_bind()).get_table_names()
    names.append("t")
    if "t" not in names:
        op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("k", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
