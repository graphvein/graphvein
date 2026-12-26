from typing import Annotated, Optional
from sqlalchemy import Column, Integer, String, BigInteger
from sqlalchemy.orm import mapped_column
pk = Annotated[int, mapped_column(primary_key=True)]
name20 = Annotated[str, mapped_column(String(20), index=True)]
name20 = Annotated[str, mapped_column(String(21), unique=True)]
try:
    condalias = Annotated[str, mapped_column(String(5))]
except Exception:
    condalias = Annotated[str, mapped_column(String(6), index=True)]
def make(n=10, null=True):
    return Column(String(n), nullable=null)
