"""reflection guards read through an inspector (AL-C4)

Revision ID: l2
Revises: l1
"""
from alembic import op
import sqlalchemy as sa

revision = "l2"
down_revision = "l1"
branch_labels = None
depends_on = None


def upgrade():
    conn = op.get_bind()
    inspector = sa.inspect(conn)
    alpha_columns = [column["name"] for column in inspector.get_columns("alpha")]
    beta_uniques = inspector.get_unique_constraints("beta")
    gamma_indexes = {index["name"] for index in inspector.get_indexes("gamma")}
    if "note" not in alpha_columns:
        op.add_column("alpha", sa.Column("note2", sa.Text(), nullable=True))
    if "flag" not in alpha_columns:
        with op.batch_alter_table("alpha") as batch_op:
            batch_op.add_column(sa.Column("flag", sa.Boolean(), nullable=True))
    if not any(constraint["column_names"] == ["label"] for constraint in beta_uniques):
        with op.batch_alter_table("beta") as batch_op:
            batch_op.create_unique_constraint("uq_beta_label", ["label"])
    if "ix_gamma_id" in gamma_indexes:
        op.drop_index("ix_gamma_id", table_name="gamma")
    beta_names = [constraint["name"] for constraint in sa.inspect(conn).get_unique_constraints("beta")]
    if "uq_beta_label" in beta_names:
        op.add_column("beta", sa.Column("checked", sa.Integer(), nullable=True))


def downgrade():
    pass
