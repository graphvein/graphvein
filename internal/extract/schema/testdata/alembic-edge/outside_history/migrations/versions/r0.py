"""a database function makes a table beside the one it is given"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute("SELECT add_history('t')")


def downgrade():
    pass
