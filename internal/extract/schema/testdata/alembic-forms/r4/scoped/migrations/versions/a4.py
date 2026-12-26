"""an Enum created by its create method; ALTER TABLE with a foreign key ON DELETE CASCADE changes only its table; a tuple assignment

Revision ID: a4
Revises: a3
"""
from alembic import op
import sqlalchemy as sa

revision = "a4"
down_revision = 'a3'
branch_labels = None
depends_on = None


def upgrade():
    kind = sa.Enum("x", "y", name="kind")
    kind.create(op.get_bind(), checkfirst=True)
    first, second = ("t4", "t5")
    op.execute("ALTER TABLE t4 ADD COLUMN t5_id INTEGER REFERENCES t5(id) ON DELETE CASCADE")


def downgrade():
    pass
