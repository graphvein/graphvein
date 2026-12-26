"""DROP INDEX ... CASCADE may drop dependents in other tables

Revision ID: b2
Revises: b1
"""
from alembic import op
import sqlalchemy as sa

revision = "b2"
down_revision = 'b1'
branch_labels = None
depends_on = None


def upgrade():
    op.execute("DROP INDEX ix_p1_c CASCADE")
    op.add_column("p2", sa.Column("late", sa.Integer(), nullable=True))


def downgrade():
    pass
