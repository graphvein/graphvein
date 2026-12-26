"""the tables before it"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("p", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("b", sa.Integer()))
    op.create_table("u", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("b", sa.Integer()))


def downgrade():
    pass
