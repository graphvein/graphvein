"""left"""
from alembic import op
import sqlalchemy as sa

revision = "ra"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t") as batch:
        batch.create_unique_constraint("uq_t_d", ["d"])


def downgrade():
    pass
