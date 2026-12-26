from app.models import Base
from sqlalchemy.orm import Mapped, mapped_column


class Audit(Base):
    __tablename__ = "audit"
    id: Mapped[int] = mapped_column(primary_key=True)
