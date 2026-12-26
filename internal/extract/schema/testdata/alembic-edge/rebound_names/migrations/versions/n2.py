"""a walrus rebinds a parameter"""
from alembic import op
import sqlalchemy as sa

revision = "n2"
down_revision = 'n1'
branch_labels = None
depends_on = None


def make(name):
    if (name := "w_two"):
        pass
    op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))


def upgrade():
    make("w_one")


def downgrade():
    pass
