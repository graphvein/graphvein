"""base

Revision ID: h1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "h1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("account", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("name", sa.String(40), nullable=True))
    op.create_table("audit", sa.Column("id", sa.Integer(), primary_key=True))
