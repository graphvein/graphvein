"""a guard on the dropped table is not decided; a create proves the other was gone"""
from alembic import op
import sqlalchemy as sa

revision = "r2"
down_revision = 'r1'
branch_labels = None
depends_on = None


def upgrade():
    if "m" not in sa.inspect(op.get_bind()).get_table_names():
        op.create_table("m", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("new", sa.Integer()))
    op.create_table("n", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("x", sa.Integer()))


def downgrade():
    pass
