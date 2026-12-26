"""merge"""
from alembic import op
import sqlalchemy as sa

revision = "rm"
down_revision = ('ra', 'rb')
branch_labels = None
depends_on = None


def upgrade():
    pass


def downgrade():
    pass
