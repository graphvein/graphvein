"""an operation in the argument of a log call"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


import logging


def _drop():
    op.drop_table("t")


def upgrade():
    logging.info("dropped %s", _drop())


def downgrade():
    pass
