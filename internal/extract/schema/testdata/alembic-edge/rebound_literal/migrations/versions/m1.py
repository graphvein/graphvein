"""a parameter rebound to a literal keeps being read"""
from alembic import op
import sqlalchemy as sa

revision = "m1"
down_revision = None
branch_labels = None
depends_on = None


def make(name):
    op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))
    name = "second"
    op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))


def upgrade():
    make("first")


def downgrade():
    pass
