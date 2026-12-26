"""a sequence OWNED BY a column (AL-O8)

Revision ID: ow1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "ow1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("owned_t", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute("CREATE SEQUENCE owned_t_seq OWNED BY owned_t.id")
