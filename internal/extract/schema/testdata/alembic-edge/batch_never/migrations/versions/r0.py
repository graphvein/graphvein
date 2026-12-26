"""a parent and a child"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("p", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("code", sa.String(5), unique=True))
    op.create_table("c", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("pcode", sa.String(5), sa.ForeignKey("p.code")), sa.Column("pid", sa.Integer(), sa.ForeignKey("p.id")))


def downgrade():
    pass
