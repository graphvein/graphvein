"""module code writes globals() after the constant"""
from alembic import op
import sqlalchemy as sa

revision = "a1"
down_revision = 'a0'
branch_labels = None
depends_on = None


X = "x_one"
globals()["X"] = "x_two"


def upgrade():
    op.create_table(X, sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
