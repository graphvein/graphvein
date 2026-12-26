"""a proven failure (AL-P1)

Revision ID: p1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "p1"
down_revision = None


def upgrade():
    op.create_table("first", sa.Column("id", sa.Integer(), primary_key=True))
    op.drop_table("never_created")
    op.create_table("after", sa.Column("id", sa.Integer(), primary_key=True))
