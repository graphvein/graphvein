"""a key to a table that literal SQL alters without dropping or renaming a column"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("owner", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("n", sa.Integer(), nullable=True))
    op.create_table("gone", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("n", sa.Integer(), nullable=True))
    op.create_table("item", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("owner", sa.Integer(), sa.ForeignKey("owner.id")))
    op.create_table("part", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("gone", sa.Integer(), sa.ForeignKey("gone.id")))
    op.execute("ALTER TABLE owner ADD COLUMN extra INTEGER")
    op.execute("ALTER TABLE gone RENAME COLUMN id TO pk")


def downgrade():
    pass
