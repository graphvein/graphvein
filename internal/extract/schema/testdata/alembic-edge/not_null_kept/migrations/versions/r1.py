"""MySQL and SQL Server drop NOT NULL unless the operation repeats it"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t") as batch:
        batch.alter_column("a", type_=sa.BigInteger())
        batch.alter_column("b", new_column_name="e", existing_type=sa.String(10))
        batch.alter_column("c", type_=sa.BigInteger(), existing_nullable=False)
        batch.alter_column("d", new_column_name="f")


def downgrade():
    pass
