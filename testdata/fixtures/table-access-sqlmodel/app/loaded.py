"""Rows CT-P7 and CT-P8: objects that a session read or a function returned.

Every function takes a session with one row per table (id 1) and is run by the
oracle (scripts/oracle/sql_tables_loaded.sh). A function whose name starts
with refused_ claims no write.
"""
from typing import Optional

import sqlalchemy as sa
from sqlmodel import Session, select

from app.models import Item, ItemCreate, Team, User


class NotFound(Exception):
    pass


def log(value):
    return value


# Reading forms.


def get_update(session: Session, data: ItemCreate):
    item = session.get(Item, 1)
    if not item:
        raise NotFound()
    if item.owner_id == 5:
        raise NotFound()
    item.sqlmodel_update(data.model_dump())
    session.add(item)
    session.commit()
    session.refresh(item)
    return item


def get_delete(session: Session):
    item = session.get(Item, 1)
    if item is None:
        raise NotFound()
    session.delete(item)
    session.commit()


def get_one_delete(session: Session):
    item = session.get_one(Item, 1)
    session.delete(item)
    session.commit()


def exec_first(session: Session):
    team = session.exec(select(Team).where(Team.id == 1)).first()
    if team:
        team.name = "other"
        session.add(team)
        session.commit()


def exec_one_statement(session: Session):
    statement = select(User)
    statement = statement.where(User.id == 1)
    user = session.exec(statement).one()
    session.delete(user)
    session.commit()


def exec_result(session: Session):
    result = session.exec(select(User).where(User.id == 1).limit(1))
    user = result.one_or_none()
    user.name += "x"
    session.merge(user)
    session.commit()


def exec_loop(session: Session):
    items = session.exec(select(Item)).all()
    for item in items:
        session.delete(item)
    session.commit()


def exec_loop_direct(session: Session):
    for item in session.exec(select(Item)):
        item.title = "other"
        session.add(item)
    session.commit()


def scalars_first(session: Session):
    item = session.scalars(sa.select(Item).where(Item.id == 1)).first()
    session.delete(item)
    session.commit()


def scalar(session: Session):
    item = session.scalar(sa.select(Item).order_by(Item.id))
    setattr(item, "title", "other")
    session.add(item)
    session.commit()


def execute_scalar_one(session: Session):
    result = session.execute(sa.select(Team).where(Team.id == 1))
    team = result.scalar_one_or_none()
    team.name = "other"
    session.add(team)
    session.commit()


def execute_scalars(session: Session):
    team = session.execute(sa.select(Team)).scalars().first()
    team.name = "other"
    session.add(team)
    session.commit()


# What stands between the reading and the call.


def read_twice(session: Session, flag: bool):
    if flag:
        item = session.get(Item, 1)
    else:
        item = session.exec(select(Item)).first()
    session.delete(item)
    session.commit()


def create_first(session: Session, flag: bool):
    # The early branch returns: the object below is the one that was read.
    item = session.get(Item, 7 if flag else 1)
    if item is None:
        item = Item(title="new")
        session.add(item)
        session.commit()
        return item
    item.title = "other"
    session.add(item)
    session.commit()
    return item


def create_or_change(session: Session, flag: bool):
    item = session.get(Item, 7 if flag else 1)
    if item is None:
        item = Item(title="new")
    item.title = "other"
    session.add(item)
    session.commit()


def set_again(session: Session):
    # Two classes, one after the other: each call has its own.
    row = session.get(Item, 1)
    session.delete(row)
    row = session.get(Team, 1)
    row.name = "other"
    session.add(row)
    session.commit()


# A function's return annotation (TA-V5).


def find_item(session: Session, item_id: int) -> Item | None:
    return session.get(Item, item_id)


class Items:
    @staticmethod
    def find(session: Session, item_id: int) -> Optional[Item]:
        return session.get(Item, item_id)

    def load(self, session: Session) -> Item:
        return session.get_one(Item, 1)

    def remove(self, session: Session):
        item = self.load(session)
        session.delete(item)
        session.commit()


def returned_delete(session: Session):
    item = find_item(session, 1)
    session.delete(item)
    session.commit()


def returned_change(session: Session):
    item = Items.find(session, 1)
    item.title = "other"
    session.add(item)
    session.commit()


def returned_method(session: Session):
    items = Items()
    item = items.load(session)
    session.delete(item)
    session.commit()


# Changes that a commit saves without add() (CT-P8).


def commit_change(session: Session):
    item = session.get(Item, 1)
    item.title = "other"
    session.commit()


def commit_setattr(session: Session):
    item = session.get(Item, 1)
    for key, value in {"title": "other"}.items():
        setattr(item, key, value)
    session.flush()


def commit_loop(session: Session):
    for team in session.exec(select(Team)).all():
        team.name = "other"
    session.commit()


def commit_update(session: Session, data: ItemCreate):
    item = session.exec(select(Item)).one()
    item.sqlmodel_update(data)
    session.commit()


# A parameter that is set again (CT-P4): its annotation is the name's type.


def parameter_set_again(session: Session, item: Item, flag: bool):
    if flag:
        item = log(item)
    session.add(item)
    session.commit()


# Refusals: no write is claimed.


def refused_parameter_of_another_class(session: Session, item: Item, flag: bool):
    if flag:
        item = session.get(Team, 1)
    session.delete(item)


def refused_unchanged(session: Session):
    # add() of an object that was only read sends nothing.
    item = session.get(Item, 1)
    session.add(item)
    session.commit()


def refused_two_classes(session: Session, flag: bool):
    row = session.get(Item, 1)
    if flag:
        row = session.get(Team, 1)
    session.delete(row)
    session.commit()


def refused_columns(session: Session):
    row = session.exec(select(Item.id, Item.title)).first()
    try:
        session.delete(row)
    except Exception:
        pass


def refused_two_entities(session: Session):
    row = session.exec(select(Item, Team)).first()
    try:
        session.delete(row)
    except Exception:
        pass


def refused_rows(session: Session):
    # SQLAlchemy's execute() gives rows, not objects.
    row = session.execute(sa.select(Item)).first()
    try:
        session.delete(row)
    except Exception:
        pass


def refused_exec_sqlalchemy_select(session: Session):
    # So does exec() with SQLAlchemy's select.
    row = session.exec(sa.select(Item)).first()
    try:
        session.delete(row)
    except Exception:
        pass


def refused_handed_out(session: Session):
    item = session.get(Item, 1)
    log(item)
    session.delete(item)
    session.commit()


def refused_change_in_other_branch(session: Session, flag: bool):
    item = session.get(Item, 1)
    if flag:
        item.title = "other"
        session.rollback()
    else:
        session.add(item)
        session.commit()


def refused_change_of_another(session: Session):
    item = session.get(Item, 1)
    item.title = "other"
    session.rollback()
    item = session.get(Item, 1)
    session.add(item)
    session.commit()


def refused_unpacked(session: Session):
    item, _ = session.get(Item, 1), None
    session.delete(item)
    session.commit()


def refused_not_annotated(session: Session):
    item = log(session.get(Item, 1))
    session.delete(item)
    session.commit()


def refused_not_saved(session: Session):
    # No commit in this function.
    item = session.get(Item, 1)
    item.title = "other"


def refused_other_session(session: Session, other: Session):
    item = session.get(Item, 1)
    item.title = "other"
    other.commit()


def refused_nested(session: Session):
    item = session.get(Item, 1)

    def swap():
        nonlocal item
        item = session.get(Team, 1)

    swap()
    session.delete(item)
    session.commit()


def refused_match(session: Session):
    item = session.get(Item, 1)
    match [session.get(Team, 1)]:
        case [item]:
            pass
    session.delete(item)
    session.commit()
