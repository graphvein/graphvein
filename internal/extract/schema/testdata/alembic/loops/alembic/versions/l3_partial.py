"""a column guard on a table partial only for its index (AL-C4)

Revision ID: l3
Revises: l2
"""
from alembic import op
import sqlalchemy as sa

revision = "l3"
down_revision = "l2"
branch_labels = None
depends_on = None


def upgrade():
    op.create_index("ix_delta_lower", "delta", [sa.text("lower(extra)")])
    conn = op.get_bind()
    insp = sa.inspect(conn)
    delta_columns = [c["name"] for c in insp.get_columns("delta")]
    if "extra2" not in delta_columns:
        op.add_column("delta", sa.Column("extra2", sa.Integer(), nullable=True))


def downgrade():
    pass
