from sqlalchemy import exists, func, select, text, or_, and_, desc, case, distinct
from sqlalchemy.orm import Session, aliased, sessionmaker, scoped_session, Query

from app.m import Animal, Dog, Item, Note, Report, Tag, User


def s_held_join(session: Session):
    stmt = select(User)
    return session.execute(stmt.join(Item)).all()
def s_held_once(session: Session):
    stmt = select(User)
    return session.execute(stmt).all()
def s_held_scalars(session: Session):
    stmt = select(User)
    return session.scalars(stmt.where(User.id == Item.owner_id)).all()
def s_held_with(session: Session):
    stmt = select(User)
    return session.execute(stmt.with_only_columns(Item.id)).all()
def s_held_two(session: Session):
    a = select(User)
    b = a.join(Item)
    return session.execute(b).all()
def s_join_on_alias(session: Session):
    return session.execute(select(User).join(Item, and_(Item.owner_id == User.id, Item.notes.any()))).all()
def s_order_sub(session: Session):
    return session.execute(select(User).order_by(select(func.max(Item.id)).scalar_subquery())).all()
def s_label(session: Session):
    return session.execute(select(User.id.label("x"), Item.id.label("y"))).all()
def s_select_from_col(session: Session):
    return session.execute(select(User.id).select_from(Item).join(User)).all()
def s_case(session: Session):
    return session.execute(select(case((Item.id > 1, 1), else_=0), User.id)).all()
def s_get_dog(session: Session):
    return session.get(Dog, 1)
def s_correlate(session: Session):
    return session.execute(select(User).where(User.id == select(Item.owner_id).where(Item.owner_id == User.id).scalar_subquery())).all()
def s_filter_by(session: Session):
    return session.execute(select(User).filter_by(name="x")).all()
def s_filter_by_rel(session: Session):
    return session.execute(select(Item).filter_by(owner=None)).all()
def s_star(session: Session):
    conds = [User.id == Item.owner_id]
    return session.execute(select(User).where(*conds)).all()
def s_cond_var(session: Session):
    c = User.items.any()
    return session.execute(select(User).where(c)).all()

def l_two_uses(session: Session):
    q = session.query(User)
    n = q.count()
    return n, q.join(Item).all()
def l_two_uses_read(session: Session):
    q = session.query(User)
    n = q.count()
    return n, q.all()
def l_nested_fn(session: Session):
    def inner():
        return session.query(User).all()
    return inner()
def l_lambda(session: Session):
    f = lambda: session.query(User).all()
    return f()
def l_join_onclause_kw(session: Session):
    return session.query(User).join(Item, onclause=User.id == Item.owner_id).all()
def l_join_multi(session: Session):
    return session.query(User).join(Item).join(Note).all()
def l_join_aliased(session: Session):
    I = aliased(Item)
    return session.query(User).join(I, I.owner_id == User.id).all()
def l_alias_entity(session: Session):
    U = aliased(User)
    return session.query(U).all()
def l_with_entities_twice(session: Session):
    return session.query(User).join(Item).with_entities(Note.id).all()
def l_with_entities_after_filter_join(session: Session):
    return session.query(User).select_from(Item).with_entities(Item.id).all()
def l_select_from_then_other(session: Session):
    return session.query(User).select_from(Item).all()
def l_select_from_only(session: Session):
    return session.query(func.max(Item.id)).select_from(User).scalar()
def l_group(session: Session):
    return session.query(User.name, func.count(User.id)).group_by(User.name).having(func.count(User.id) > 0).all()
def l_get_colprop(session: Session):
    return session.query(Report).get(1)
def l_update_ret(session: Session):
    n = session.query(User).filter(User.id == 1).update({User.name: Item.title}, synchronize_session=False)
    return n
def l_delete_sub(session: Session):
    session.query(Item).filter(Item.owner_id.in_(session.query(User.id).filter(User.name == "zz"))).delete(synchronize_session=False)
def l_delete_list(session: Session):
    ids = session.query(User.id)
    session.query(Item).filter(Item.owner_id.in_(ids)).delete(synchronize_session=False)
def l_held_delete_and_read(session: Session):
    q = session.query(User).filter(User.id == 77)
    q.all()
    q.delete()
def l_held_if(session: Session):
    if session:
        q = session.query(User)
    else:
        q = session.query(Item)
    return q.all()
def l_held_if_delete(session: Session):
    if session:
        q = session.query(User).filter(User.id == 88)
    else:
        q = session.query(Item)
    q.delete()
def l_attr_hold(session: Session):
    class O: pass
    o = O(); o.q = session.query(User)
    return o.q.join(Item).all()
def l_ret_chain(session: Session):
    return base_q(session).join(Item).all()
def base_q(session: Session):
    return session.query(User)
def l_string_col(session: Session):
    return session.query(User).order_by("name").all()
def l_session_get(session: Session):
    cache_session = {}
    return cache_session.get(User)
def l_exists_any(session: Session):
    return session.query(User.id).filter(~User.items.any()).all()
def l_rel_eq(session: Session):
    u = session.query(User).first()
    return session.query(Item).filter(Item.owner == u).all()
def l_with_parent(session: Session):
    from sqlalchemy.orm import with_parent
    u = session.query(User).first()
    return session.query(Item).filter(with_parent(u, User.items)).all()
def l_tuple(session: Session):
    from sqlalchemy import tuple_
    return session.query(User).filter(tuple_(User.id, Item.id).in_([(1, 1)])).all()
def l_kw_entity(session: Session):
    return session.query(User).filter_by(name=Item.title).all()
def l_delete_joined(session: Session):
    q = session.query(User).join(Item)
    q.count()
def l_count_wrap(session: Session):
    return session.query(func.count(distinct(User.name))).scalar()
def l_limit_from_sub(session: Session):
    return session.query(User).limit(session.query(Item).count()).all()
def l_merge(session: Session):
    session.query(User).filter(User.id == 1).update(dict(name="w"))
