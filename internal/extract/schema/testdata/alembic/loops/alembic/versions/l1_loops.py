"""fixed loops (AL-C5) and the revision module's helpers (AL-C6)

Revision ID: l1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "l1"
down_revision = None
branch_labels = None
depends_on = None

TABLES = ("alpha", "beta")
INDEXES = (
    ("ix_alpha_label", "alpha", "label"),
    ("ix_beta_label", "beta", "label"),
)
GAMMA = "gamma"


def _add_note(table, column):
    op.add_column(table, sa.Column(column, sa.String(40), nullable=True))


def _named_index(name, table, columns):
    """An index with a written name."""
    op.create_index(name, table, columns)


def upgrade():
    for name in TABLES:
        op.create_table(
            name,
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("label", sa.String(20), nullable=False),
        )
    for ix, table, column in INDEXES:
        op.create_index(ix, table, [column], unique=False)
    for name in [GAMMA, "delta"]:
        op.create_table(name, sa.Column("id", sa.Integer(), primary_key=True))
    _add_note("alpha", "note")
    _add_note(table="beta", column="note")
    _named_index("ix_gamma_id", "gamma", ["id"])
    for t, c in (("delta", "extra"),):
        _add_note(t, c)


def downgrade():
    pass
