"""base tables: module constants, op.f constraint names, try/finally

Revision ID: g1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "g1"
down_revision = None
branch_labels = None
depends_on = None

POST = "post"
AUTHOR_ID = "author_id"


def upgrade():
    op.create_table(
        "author",
        sa.Column("id", sa.Integer(), nullable=False),
        sa.Column("name", sa.String(50), nullable=False),
        sa.PrimaryKeyConstraint("id", name=op.f("pk_author")),
        sa.UniqueConstraint("name", name=op.f("uq_author_name")),
    )
    op.create_table(
        POST,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column(AUTHOR_ID, sa.Integer(), nullable=True),
        sa.Column("title", sa.String(80), nullable=False),
        sa.ForeignKeyConstraint([AUTHOR_ID], ["author.id"], name=op.f("fk_post_author_id_author"), ondelete="CASCADE"),
    )
    try:
        op.create_index("ix_post_title", POST, ["title"])
    finally:
        op.execute("SELECT 1")


def downgrade():
    pass
