"""two tables"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("m", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("old", sa.Integer()))
    op.create_table("n", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
