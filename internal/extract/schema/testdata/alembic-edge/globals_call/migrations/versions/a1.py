"""a call the pass does not read rebinds the constant"""
from alembic import op
import sqlalchemy as sa

revision = "a1"
down_revision = 'a0'
branch_labels = None
depends_on = None


from edgehelp import flip

X = "x_one"


def upgrade():
    flip()
    op.create_table(X, sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("y", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
