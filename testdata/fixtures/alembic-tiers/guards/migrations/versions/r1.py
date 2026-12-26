import sqlalchemy as sa
from alembic import op

revision = "r1"
down_revision = "r0"


def upgrade():
    insp = sa.inspect(op.get_bind())
    if insp.has_table("p"):
        op.create_table("made", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("p", sa.Integer(), sa.ForeignKey("p.id")))
        op.create_foreign_key("fk_t_p", "t", "p", ["ref"], ["id"])
        op.create_unique_constraint("uq_t_k", "t", ["k"])
        op.alter_column("t", "k", nullable=False, existing_type=sa.Integer())
        op.drop_column("p", "z")
        op.create_index("ix_q_p", "q", ["p"])
