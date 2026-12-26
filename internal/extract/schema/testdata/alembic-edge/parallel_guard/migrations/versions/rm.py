"""merge"""
from alembic import op
import sqlalchemy as sa

revision = "rm"
down_revision = ('ra', 'rb')
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("after", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
