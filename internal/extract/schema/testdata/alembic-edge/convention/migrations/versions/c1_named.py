"""written names under a convention that names constraint_name for uq and ck"""
from alembic import op
import sqlalchemy as sa

revision = "c1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("users", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("email", sa.String(50)), sa.Column("nick", sa.String(50)),
        sa.UniqueConstraint("email", name="email_key"), sa.CheckConstraint("id > 0", name="positive"))
    op.create_table("item", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("owner", sa.Integer()), sa.Column("a", sa.Integer()), sa.Column("b", sa.Integer()),
        sa.ForeignKeyConstraint(["owner"], ["users.id"], name="fk_item_owner"), sa.UniqueConstraint("a", name=op.f("uq_item_a")))
    op.create_index("ix_item_b", "item", ["b"])


def downgrade():
    pass
