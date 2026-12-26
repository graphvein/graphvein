"""a call among an operation's arguments rebinds the constant"""
from alembic import op
import sqlalchemy as sa

revision = "a1"
down_revision = 'a0'
branch_labels = None
depends_on = None


from edgeargs import flip

X = "x_one"


def upgrade():
    op.add_column("kept", sa.Column("n", sa.Integer(), comment=flip()))
    op.add_column("kept", sa.Column(X, sa.Integer()))


def downgrade():
    pass
