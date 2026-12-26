"""a recreating batch adds, drops and renames"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t", recreate="always") as batch:
        batch.add_column(sa.Column("e", sa.Integer()))
        batch.drop_column("d")
        batch.alter_column("b", new_column_name="bb")
    with op.batch_alter_table("only", recreate="always") as batch:
        batch.add_column(sa.Column("y", sa.Integer()))
        batch.add_column(sa.Column("z", sa.Integer()))


def downgrade():
    pass
