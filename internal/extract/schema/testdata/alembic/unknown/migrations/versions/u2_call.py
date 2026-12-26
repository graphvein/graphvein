"""a call of another module's function: the set partial from here, and
the facts of every held table no longer claimed (AL-C7)

Revision ID: u2
Revises: u1
"""
from alembic import op

import unknown_ops

revision = "u2"
down_revision = "u1"
branch_labels = None
depends_on = None


def upgrade():
    unknown_ops.add_column(op)


def downgrade():
    pass
