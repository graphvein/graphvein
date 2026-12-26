"""the extension column becomes the key"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.drop_column("item", "id")
    op.alter_column("item", "key", nullable=False)
    op.create_primary_key("item_pkey", "item", ["key"])


def downgrade():
    pass
