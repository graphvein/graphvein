"""two tables"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("item", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("ts", sa.DateTime(), nullable=False))
    op.create_table("other", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute("INSERT INTO other (id) VALUES (abs(-3))")
    op.execute("UPDATE other SET id = coalesce(id, 1) WHERE lower(cast(id as varchar(9))) = '3'")


def downgrade():
    pass
