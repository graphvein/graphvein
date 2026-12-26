"""item before tag (probe F9: the inline foreign key names a table created later)

Revision ID: 2222bbbb
Revises: 1111aaaa
"""
from alembic import op
import sqlalchemy as sa

revision = "2222bbbb"
down_revision = "1111aaaa"
branch_labels = None
depends_on = None


def upgrade():
    op.create_table(
        "item",
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("title", sa.String(32)),
        sa.Column("owner_id", sa.Integer(), sa.ForeignKey("owner.id", ondelete="CASCADE")),
        sa.Column("tag_id", sa.Integer(), sa.ForeignKey("tag.id")),
    )
    op.create_index("ix_item_title", "item", ["title"])
    op.create_table("tag", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    op.drop_table("tag")
    op.drop_table("item")
