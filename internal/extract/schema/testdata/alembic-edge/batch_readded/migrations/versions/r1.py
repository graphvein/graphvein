"""a column dropped and added again keeps its keys in a recreated table"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("t", recreate="always") as batch:
        batch.drop_column("b")
        batch.add_column(sa.Column("b", sa.Integer()))


def downgrade():
    pass
