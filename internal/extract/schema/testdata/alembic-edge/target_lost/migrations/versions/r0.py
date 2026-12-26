"""two targets and their referrers"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("p1", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("p2", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("c", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("p1", sa.Integer(), sa.ForeignKey("p1.id")), sa.Column("p2", sa.Integer(), sa.ForeignKey("p2.id")))


def downgrade():
    pass
