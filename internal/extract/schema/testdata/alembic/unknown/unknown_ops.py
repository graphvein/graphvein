"""A module of the fixture whose function the pass does not follow."""
import sqlalchemy as sa


def add_column(op):
    op.add_column("a", sa.Column("extra", sa.Integer(), nullable=True))
