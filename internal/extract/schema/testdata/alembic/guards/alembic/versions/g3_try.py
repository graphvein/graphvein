"""try with handlers that re-raise; an import inside upgrade()

Revision ID: g3
Revises: g2
"""
import logging

from alembic import op
import sqlalchemy as sa

revision = "g3"
down_revision = "g2"
branch_labels = None
depends_on = None

logger = logging.getLogger(__name__)


def upgrade():
    from guardhelp import migration

    conn = op.get_bind()
    try:
        op.add_column("tag", sa.Column("color", sa.String(7), nullable=True))
        op.create_index("ix_tag_label", "tag", ["label"], unique=True)
    except Exception:
        logger.warning("adding the tag color failed")
        raise
    else:
        op.execute("SELECT 2")
    if not migration.table_exists("post_tag", conn):
        op.create_table(
            "post_tag",
            sa.Column("post_id", sa.Integer(), sa.ForeignKey("post.id"), nullable=False),
            sa.Column("tag_id", sa.Integer(), sa.ForeignKey("tag.id"), nullable=False),
            sa.PrimaryKeyConstraint("post_id", "tag_id", name=op.f("pk_post_tag")),
        )


def downgrade():
    pass
