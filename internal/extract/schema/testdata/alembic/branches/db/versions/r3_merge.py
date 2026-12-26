"""merge heads"""

revision: str = "r3"
down_revision: tuple[str, str] = ("r1", "r2")
branch_labels = None
depends_on = None


def upgrade() -> None:
    pass


def downgrade() -> None:
    pass
