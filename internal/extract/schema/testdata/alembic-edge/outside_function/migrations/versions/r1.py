"""a function the database image brings makes an index"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.execute("SELECT create_hypertable('item', 'ts')")


def downgrade():
    pass
