"""a plug-in, a default-branch operation, a proven failure

Revision ID: u2
Revises: u1
"""
from alembic import op
import sqlalchemy as sa

revision = "u2"
down_revision = "u1"


def upgrade():
    op.create_table("other", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_entity(object())
    op.create_table_comment("other", "a comment")
