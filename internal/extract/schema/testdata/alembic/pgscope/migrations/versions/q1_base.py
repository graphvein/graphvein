"""tables for the Postgres-only literal SQL of AL-O8 and AL-C7

Revision ID: q1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "q1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("owner", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("g", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("v", sa.Integer(), nullable=True))
    op.create_table("h", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("w", sa.Integer(), nullable=True))
    op.create_table("k", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("u", sa.Integer(), nullable=True))
    op.create_index("ix_g_v", "g", ["v"])


def downgrade():
    pass
