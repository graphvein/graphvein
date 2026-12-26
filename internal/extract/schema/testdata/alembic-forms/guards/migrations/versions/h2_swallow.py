"""a try whose handler only logs: AL-A2 (proposed), refused until approved

Revision ID: h2
Revises: h1
"""
from alembic import op
import sqlalchemy as sa

from helpers import checks

revision = "h2"
down_revision = "h1"
branch_labels = None
depends_on = None


def upgrade():
    conn = op.get_bind()
    if not checks.table_exists("session", conn):
        op.create_table("session", sa.Column("id", sa.Integer(), primary_key=True))
    try:
        op.add_column("account", sa.Column("email", sa.String(120), nullable=True))
    except Exception as e:
        print(e)
