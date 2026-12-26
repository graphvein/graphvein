import sqlalchemy as sa
from alembic import op

revision = "r0"
down_revision = None


def upgrade():
    op.create_table("p", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("z", sa.Integer()))
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("ref", sa.Integer()), sa.Column("k", sa.Integer()))
    op.create_table("q", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("p", sa.Integer(), sa.ForeignKey("p.id")))
