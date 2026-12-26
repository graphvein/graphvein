"""SET search_path: the later unqualified names land in pg_temp (AL-O8)

Revision ID: p2
Revises: p1
"""
from alembic import op
import sqlalchemy as sa

revision = "p2"
down_revision = "p1"
branch_labels = None
depends_on = None


def upgrade():
    op.execute("SET search_path TO pg_temp, public")
    op.create_table("b", sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass
