from sqlalchemy import select
from sqlalchemy.orm import Session
from app.m import Item, User
def s_lam(session: Session): return (lambda User: session.execute(select(User)).all())(Item)
