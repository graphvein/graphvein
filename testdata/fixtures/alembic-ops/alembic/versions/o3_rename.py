"""rename, drops

Revision ID: o3
Revises: o2
"""
from alembic import op
import sqlalchemy as sa

revision = "o3"
down_revision = "o2"
branch_labels = None
depends_on = None


def upgrade():
    op.rename_table("post", "article")
    op.drop_index("ix_post_title", table_name="article")
    with op.batch_alter_table("article") as batch_op:
        batch_op.drop_constraint("uq_post_title", type_="unique")
        batch_op.alter_column("views", new_column_name="view_count")
    with op.batch_alter_table("user") as batch_op:
        batch_op.drop_index("ix_user_name")
        batch_op.drop_column("name")
    insp = sa.inspect(op.get_bind())
    if insp.has_table("article"):
        op.add_column("article", sa.Column("slug", sa.String(80)))
    op.create_table(
        "article_tag",
        sa.Column("article_id", sa.Integer(), nullable=False),
        sa.Column("tag_id", sa.Integer(), nullable=False),
        sa.PrimaryKeyConstraint("article_id", "tag_id"),
    )
    with op.batch_alter_table("article_tag") as batch_op:
        batch_op.create_foreign_key("fk_article_tag_tag", "tag", ["tag_id"], ["id"])


def downgrade():
    pass
