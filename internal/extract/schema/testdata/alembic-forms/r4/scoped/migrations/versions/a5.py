"""alter_column on a computed table name: the attributes of every table

Revision ID: a5
Revises: a4
"""
from alembic import op
import sqlalchemy as sa

revision = "a5"
down_revision = 'a4'
branch_labels = None
depends_on = None

TABLES = ["t6"]


def upgrade():
    name = TABLES[0]
    op.alter_column(name, "c", nullable=False)


def downgrade():
    pass
