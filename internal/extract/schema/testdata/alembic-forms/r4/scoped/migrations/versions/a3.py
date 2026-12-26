"""a try whose handler calls the module's imported logger (AL-C3)

Revision ID: a3
Revises: a2
"""
from alembic import op
import sqlalchemy as sa
from formslog import logger

revision = "a3"
down_revision = 'a2'
branch_labels = None
depends_on = None


def upgrade():
    try:
        op.add_column("t3", sa.Column("d", sa.Integer(), nullable=True))
    except Exception:
        logger.warning("t3.d not added")


def downgrade():
    pass
