"""a for target and a with alias rebind parameters"""
from alembic import op
import sqlalchemy as sa

revision = "n3"
down_revision = 'n2'
branch_labels = None
depends_on = None


import contextlib


def make(name, other):
    for name in ("f_two",):
        pass
    with contextlib.nullcontext("a_two") as other:
        pass
    op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table(other, sa.Column("id", sa.Integer(), primary_key=True))


def upgrade():
    make("f_one", "a_one")


def downgrade():
    pass
