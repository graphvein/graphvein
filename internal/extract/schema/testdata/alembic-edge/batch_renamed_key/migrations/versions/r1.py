"""a key names a column by the name the block gave it"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t") as batch:
        batch.alter_column("b", new_column_name="p_id", existing_type=sa.Integer())
        batch.create_foreign_key("fk_t_p", "p", ["p_id"], ["id"])
    with op.batch_alter_table("u") as batch:
        batch.alter_column("b", new_column_name="bb", existing_type=sa.Integer())
        batch.create_unique_constraint("uq_u_bb", ["bb"])


def downgrade():
    pass
