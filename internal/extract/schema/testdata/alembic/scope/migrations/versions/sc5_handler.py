"""a try whose handler changes a table after the body fails (AL-C7)

Revision ID: sc5
Revises: sc4
"""
from alembic import op
import sqlalchemy as sa

revision = "sc5"
down_revision = "sc4"
branch_labels = None
depends_on = None


def upgrade():
    with op.get_context().autocommit_block():
        try:
            op.execute("SELECT * FROM no_such_table")
        except Exception:
            op.add_column("f", sa.Column("z2", sa.Integer(), nullable=True))


def downgrade():
    pass
