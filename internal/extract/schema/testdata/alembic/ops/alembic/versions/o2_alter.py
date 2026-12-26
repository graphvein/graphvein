"""batch alterations, literal SQL, guards

Revision ID: o2
Revises: o1
"""
from alembic import op
import sqlalchemy as sa

revision = "o2"
down_revision = "o1"
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("post", sa.Column("views", sa.Integer(), nullable=True))
    op.execute("UPDATE post SET views = 0")
    with op.batch_alter_table("post") as batch_op:
        batch_op.alter_column("body", nullable=False, existing_type=sa.Text())
        batch_op.create_unique_constraint("uq_post_title", ["title"])
    conn = op.get_bind()
    insp = sa.inspect(conn)
    tables = insp.get_table_names()
    if "tag" not in tables:
        op.create_table(
            "tag",
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("name", sa.String(40), nullable=False),
        )
    else:
        op.drop_table("post")
    if not op.get_context().as_sql:
        op.create_index("ix_post_views", "post", ["views"])
    with op.get_context().autocommit_block():
        op.create_index("ix_tag_name", "tag", ["name"], unique=True)


def downgrade():
    pass
