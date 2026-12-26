"""separate blocks, and one that never recreates, are read as written"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t") as batch:
        batch.alter_column("b", new_column_name="p_id", existing_type=sa.Integer())
    with op.batch_alter_table("t") as batch:
        batch.create_foreign_key("fk_t_p", "p", ["p_id"], ["id"])
    with op.batch_alter_table("t", recreate="never") as batch:
        batch.alter_column("p_id", new_column_name="q_id", existing_type=sa.Integer())
        batch.create_index("ix_t_q", ["q_id"])


def downgrade():
    pass
