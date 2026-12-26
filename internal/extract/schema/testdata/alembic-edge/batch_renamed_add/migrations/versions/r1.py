"""an added column takes the old name of a renamed one"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t") as batch:
        batch.alter_column("a", new_column_name="b", existing_type=sa.Integer())
        batch.add_column(sa.Column("a", sa.String(5)))


def downgrade():
    pass
