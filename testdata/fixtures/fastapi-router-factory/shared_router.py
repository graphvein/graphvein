from fastapi import APIRouter

# A module-level router that no app includes: the factories of review.py
# that bind it register on it, so FastAPI serves its routes through every
# include of them (one router, its own prefix), and Graphvein reads none
# of them as an instance (row FR-1).
router = APIRouter(prefix="/shared")
