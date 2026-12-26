"""an index on a table named by a computed name: the keys of every held
table (AL-C7)

Revision ID: sc9
Revises: sc8
"""
from alembic import op
import sqlalchemy as sa

revision = "sc9"
down_revision = "sc8"
branch_labels = None
depends_on = None

TABLES = ["g", "d"]


def upgrade():
    name = TABLES[0]
    op.create_index("ix_g_id_z", name, ["id", "z"])


def downgrade():
    pass
