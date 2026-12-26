"""if_exists on what the set never made; drops of columns"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("a", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer()))
    op.drop_table("never", if_exists=True)
    op.drop_column("a", "c", if_exists=True)
    op.drop_column("a", "nope", if_exists=True)


def downgrade():
    pass
