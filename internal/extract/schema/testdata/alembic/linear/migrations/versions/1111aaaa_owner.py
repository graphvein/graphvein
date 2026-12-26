"""create owner

Revision ID: 1111aaaa
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "1111aaaa"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table(
        "owner",
        sa.Column("id", sa.Integer(), nullable=False),
        sa.Column("name", sa.String(length=64), nullable=False),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index(op.f("ix_owner_name"), "owner", ["name"], unique=True)


def downgrade():
    op.drop_table("owner")
