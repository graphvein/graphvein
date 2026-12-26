"""a helper with a keyword-only parameter, an imported logger in a try
handler, warnings and clocks (AL-C7, AL-C3)

Revision ID: sc3
Revises: sc2
"""
import time
import warnings

from alembic import op
import sqlalchemy as sa
from scope_log import logger

revision = "sc3"
down_revision = "sc2"
branch_labels = None
depends_on = None


def _index(*, unique):
    with op.get_context().autocommit_block():
        op.create_index("ix_b_y", "b", ["y"], unique=unique)


def upgrade():
    started = time.time()
    with warnings.catch_warnings():
        warnings.simplefilter("ignore")
    _index(unique=False)
    try:
        op.add_column("d", sa.Column("w", sa.Integer(), nullable=True))
    except Exception:
        logger.exception("adding d.w failed after %s", time.time() - started)


def downgrade():
    pass
