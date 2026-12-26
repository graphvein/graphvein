"""SA-M8: aliases another module imports (no table of its own)."""
from typing import Annotated

from sqlalchemy import String
from sqlalchemy.orm import mapped_column

Code = Annotated[str | None, mapped_column(String, nullable=True, default=None)]
Handle = str
