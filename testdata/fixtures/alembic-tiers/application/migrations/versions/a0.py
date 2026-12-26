import sqlalchemy as sa
from alembic import op

revision = "a0"
down_revision = None


def upgrade():
    op.create_table("base", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("item", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("base", sa.Integer(), sa.ForeignKey("base.id")))
