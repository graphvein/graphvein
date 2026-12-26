"""right"""
from alembic import op
import sqlalchemy as sa

revision = "rb"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    names = sa.inspect(op.get_bind()).get_table_names()
    if "g" not in names:
        op.create_table("g", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("b", sa.Integer()))


def downgrade():
    pass
