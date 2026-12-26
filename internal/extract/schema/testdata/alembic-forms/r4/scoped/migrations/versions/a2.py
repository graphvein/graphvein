"""a session setting without effect; f-strings: a format specification is not read, a module constant of an f-string is

Revision ID: a2
Revises: a1
"""
from alembic import op
import sqlalchemy as sa

revision = "a2"
down_revision = 'a1'
branch_labels = None
depends_on = None

N = 7
BASE = "ix_t2"
CONST = f"{BASE}_id"


def upgrade():
    op.execute("SET LOCAL lock_timeout = '5s'")
    op.create_index(f"ix_t1_{N:>3}", "t1", ["id"])
    op.create_index(CONST, "t2", ["id"])


def downgrade():
    pass
