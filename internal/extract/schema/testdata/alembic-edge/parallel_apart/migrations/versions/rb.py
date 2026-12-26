"""right"""
from alembic import op
import sqlalchemy as sa

revision = "rb"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("u", sa.Column("right", sa.Integer()))
    op.create_table("y", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("u", sa.Integer(), sa.ForeignKey("u.id")))


def downgrade():
    pass
