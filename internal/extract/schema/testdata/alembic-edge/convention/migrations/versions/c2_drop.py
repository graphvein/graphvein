"""a drop writes the name as the create did, and another key keeps its unknown name"""
from alembic import op
import sqlalchemy as sa

revision = "c2"
down_revision = 'c1'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("users") as batch:
        batch.create_unique_constraint("nick_key", ["nick"])
    with op.batch_alter_table("item") as batch:
        batch.create_unique_constraint(batch.f("uq_item_b"), ["b"])


def downgrade():
    pass
