"""batch: add a column and rename another (probe F8)

Revision ID: 3333cccc
Revises: 2222bbbb
"""
from alembic import op
import sqlalchemy as sa

revision = "3333cccc"
down_revision = "2222bbbb"
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("item", schema=None) as batch_op:
        batch_op.add_column(sa.Column("description", sa.Text(), nullable=True))
        batch_op.alter_column("title", new_column_name="headline", existing_type=sa.String(32))


def downgrade():
    with op.batch_alter_table("item", schema=None) as batch_op:
        batch_op.alter_column("headline", new_column_name="title", existing_type=sa.String(32))
        batch_op.drop_column("description")
