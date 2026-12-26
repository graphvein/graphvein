from alembic import op
from shop.settings import is_production

revision = "a1"
down_revision = "a0"


def upgrade():
    if is_production():
        op.create_index("ix_item_base", "item", ["base"])
