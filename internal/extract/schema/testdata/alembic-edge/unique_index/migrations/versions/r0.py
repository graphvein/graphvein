"""unique=True with index=True is one index; a repeated unique key is one key; a named key in a Column"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("a", sa.Integer(), unique=True, index=True), sa.Column("b", sa.Integer(), unique=True), sa.UniqueConstraint("b", name="uq_t_b"))
    op.create_table("u", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("t", sa.Integer(), sa.ForeignKey("t.id", name="fk_u_t")))


def downgrade():
    pass
