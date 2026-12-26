"""left"""
from alembic import op
import sqlalchemy as sa

revision = "ra"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("x", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
