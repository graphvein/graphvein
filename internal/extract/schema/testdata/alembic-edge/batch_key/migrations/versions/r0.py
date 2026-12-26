"""a primary key made by a batch and by a plain operation"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t", sa.Column("a", sa.String(10)), sa.Column("b", sa.Integer()))
    op.create_table("s", sa.Column("a", sa.String(10), nullable=False), sa.Column("b", sa.Integer()))
    with op.batch_alter_table("t") as batch:
        batch.create_primary_key("pk_t", ["a"])
    with op.batch_alter_table("s") as batch:
        batch.create_primary_key("pk_s", ["a"])


def downgrade():
    pass
