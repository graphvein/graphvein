"""an index over a name two columns had"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t", recreate="always") as batch:
        batch.alter_column("b", new_column_name="old", existing_type=sa.Integer())
        batch.alter_column("a", new_column_name="b", existing_type=sa.Integer())
        batch.create_index("ix_t_b", ["b"])


def downgrade():
    pass
