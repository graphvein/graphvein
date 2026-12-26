"""two foreign keys over one column to one target"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t", recreate="always") as batch:
        batch.create_foreign_key("fk_t_p", "p", ["p"], ["id"])
    with op.batch_alter_table("t", recreate="always") as batch:
        batch.create_index("ix_t_p", ["p"])


def downgrade():
    pass
