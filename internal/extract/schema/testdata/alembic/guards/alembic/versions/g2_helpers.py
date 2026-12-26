"""guards through repository helpers (module-level and local imports)

Revision ID: g2
Revises: g1
"""
from alembic import op
import sqlalchemy as sa

from guardhelp import migration

revision = "g2"
down_revision = "g1"
branch_labels = None
depends_on = None

TAG = "tag"


def _has_column(conn, table, column):
    inspector = sa.inspect(conn)
    return column in [c["name"] for c in inspector.get_columns(table)]


def upgrade():
    conn = op.get_bind()
    if not migration.table_exists(TAG, conn):
        op.create_table(
            TAG,
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("label", sa.String(40), nullable=False),
        )
    if migration.table_exists("comment", conn):
        op.drop_table("comment")
    if not migration.column_exists(table_name="post", column_name="views", conn=conn):
        op.add_column("post", sa.Column("views", sa.Integer(), nullable=True))
    if _has_column(conn, "post", "title") and not _has_column(conn, "author", "email"):
        op.add_column("author", sa.Column("email", sa.String(120), nullable=True))
    if migration.has_table_inline(conn, "author"):
        op.create_index("ix_author_name", "author", ["name"])


def downgrade():
    pass
