"""an operation that fails inside a try that logs"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


import logging

log = logging.getLogger("edge")


def upgrade():
    try:
        op.create_table("a", sa.Column("id", sa.Integer(), primary_key=True))
        op.create_table("a", sa.Column("id", sa.Integer(), primary_key=True))
    except Exception:
        log.info("exists")


def downgrade():
    pass
