"""table-level refusals: loops (AL-C5), reflection guards (AL-C4), the shared Column reader

Revision ID: tb1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "tb1"
down_revision = None
branch_labels = None
depends_on = None

NAMES = ["loop_list"]


def upgrade():
    op.create_table(
        "seam_t",
        sa.Column("id", sa.Integer(), primary_key=True, nullable=True),
        sa.Column("code", sa.String(10), unique=True),
    )
    op.create_table("seam_pk", sa.Column("id", sa.Integer(), primary_key=True, nullable=True))
    op.create_table("loop_break", sa.Column("id", sa.Integer(), primary_key=True))
    for name in ("x", "y"):
        if name == "y":
            break
        op.add_column("loop_break", sa.Column(name, sa.Integer(), nullable=True))
    op.create_table("loop_list", sa.Column("id", sa.Integer(), primary_key=True))
    for name in NAMES:
        op.add_column("loop_list", sa.Column("extra", sa.Integer(), nullable=True))
    conn = op.get_bind()
    inspector = sa.inspect(conn)
    seam_uniques = [constraint["name"] for constraint in inspector.get_unique_constraints("seam_t")]
    if "uq_seam_code" not in seam_uniques:
        op.add_column("seam_t", sa.Column("guarded", sa.Integer(), nullable=True))
