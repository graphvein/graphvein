from sqlalchemy import delete, insert, select, text, update
from sqlalchemy.orm import Session

from app.flaskdb import Post, db
from app.models import Engineer, Item, Manager, User


def list_users(session: Session):
    return session.execute(select(User)).scalars().all()


def items_of(session: Session):
    return session.scalars(select(Item).join(User, Item.owner_id == User.id).where(User.name == "ada")).all()


def add_item(session: Session):
    session.execute(insert(Item).values(owner_id=1, title="new"))


def rename(session: Session):
    session.execute(update(User).where(User.id == 1).values(name="ada"))


def drop_items(session: Session):
    session.execute(delete(Item))


def get_user(session: Session, uid: int):
    return session.get(User, uid)


def create_user(session: Session, name: str):
    user = User(name=name)
    session.add(user)


def managers(session: Session):
    return session.scalars(select(Manager)).all()


def fire_managers(session: Session):
    session.execute(delete(Manager).where(Manager.budget < 0))


def hire(session: Session):
    session.add(Manager(budget=1, kind="manager"))


def engineers(session: Session):
    return session.scalars(select(Engineer)).all()


def raw_users(session: Session):
    return session.execute(text("select id, name from users where id = :id"), {"id": 1})


def posts():
    return db.session.execute(select(Post)).scalars().all()


def raw_posts():
    return db.session.execute(text("select body from post"))
