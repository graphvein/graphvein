"""f-strings of constants and loop targets (AL-K4); a block that may end
upgrade() early, then the statements after it (AL-C7)

Revision ID: sc4
Revises: sc3
"""
from alembic import op
import sqlalchemy as sa

revision = "sc4"
down_revision = "sc3"
branch_labels = None
depends_on = None

T = "c"


def upgrade():
    op.create_index(f"ix_{T}_z_id", T, ["z", "id"])
    for t in ("c", "f"):
        op.create_index(f"ix_{t}_id", t, ["id"])
    op.execute(f"UPDATE {T} SET z = 1 WHERE z IS NULL")
    flag = op.get_bind().scalar(sa.text("SELECT 1"))
    if flag != 1:
        return
    op.add_column("e", sa.Column("y2", sa.Integer(), nullable=True))


def downgrade():
    pass
