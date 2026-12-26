"""a function rebinds its parameter"""
from alembic import op
import sqlalchemy as sa

revision = "n1"
down_revision = None
branch_labels = None
depends_on = None


def make(name):
    op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))
    name = "zzz"
    op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))


def upgrade():
    make("inner")


def downgrade():
    pass
