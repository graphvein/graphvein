"""an undecided guard whose block changes one named table (AL-C7)

Revision ID: sc2
Revises: sc1
"""
from alembic import op
import sqlalchemy as sa

revision = "sc2"
down_revision = "sc1"
branch_labels = None
depends_on = None


def upgrade():
    validated: int | None = op.get_bind().scalar(sa.text("SELECT NULL"))
    if validated is None:
        op.add_column("a", sa.Column("x2", sa.Integer(), nullable=True))


def downgrade():
    pass
