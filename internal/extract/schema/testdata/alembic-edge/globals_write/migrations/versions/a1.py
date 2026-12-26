"""a function writes globals()"""
from alembic import op
import sqlalchemy as sa

revision = "a1"
down_revision = 'a0'
branch_labels = None
depends_on = None


X = "x_one"


def mutate():
    globals()["X"] = "x_two"


def upgrade():
    mutate()
    op.create_table(X, sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
