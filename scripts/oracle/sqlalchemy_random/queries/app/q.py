from sqlalchemy import delete, distinct, exists, func, literal_column, select, text, update, and_
from sqlalchemy.orm import Session, aliased, contains_eager, joinedload, selectinload, with_polymorphic

from app.m import Animal, Dog, Item, Note, Report, Tag, User


# --- select(...) forms (CT-P1)
def s_join_rel(session: Session):
    return session.execute(select(User).join(User.items)).all()
def s_outerjoin_rel(session: Session):
    return session.execute(select(User).outerjoin(User.items)).all()
def s_join_rel_m2m(session: Session):
    return session.execute(select(User).join(User.tags)).all()
def s_join_rel_target(session: Session):
    return session.execute(select(User).join(Item, User.items)).all()
def s_join_oftype(session: Session):
    return session.execute(select(User).join(User.items.of_type(Item))).all()
def s_join_rel_chain(session: Session):
    return session.execute(select(User).join(User.items).join(Item.notes)).all()
def s_where_any(session: Session):
    return session.execute(select(User).where(User.items.any())).all()
def s_where_has(session: Session):
    return session.execute(select(Item).where(Item.owner.has(name="x"))).all()
def s_where_other(session: Session):
    return session.execute(select(User).where(User.id == Item.owner_id)).all()
def s_select_from_rel(session: Session):
    return session.execute(select(func.count()).select_from(User).join(User.items)).all()
def s_with_only(session: Session):
    return session.execute(select(User).with_only_columns(Item.id)).all()
def s_with_only_same(session: Session):
    return session.execute(select(User).join(Item).with_only_columns(User.id)).all()
def s_add_columns(session: Session):
    return session.execute(select(User).add_columns(Item.id)).all()
def s_options_joined(session: Session):
    return session.execute(select(User).options(joinedload(User.items))).unique().all()
def s_options_selectin(session: Session):
    return session.execute(select(User).options(selectinload(User.items))).all()
def s_exists(session: Session):
    return session.execute(select(User).where(exists().where(Item.owner_id == User.id))).all()
def s_where_in_select(session: Session):
    return session.execute(select(User).where(User.id.in_(select(Item.owner_id)))).all()
def s_order_by_other(session: Session):
    return session.execute(select(User.id).order_by(Item.id)).all()
def s_rel_entity(session: Session):
    return session.execute(select(User.items)).all()
def s_union(session: Session):
    return session.execute(select(User.id).union(select(Item.id))).all()
def s_aliased_local(session: Session):
    U = aliased(User)
    return session.execute(select(U)).all()
def s_aliased_local2(session: Session):
    I = aliased(Item)
    return session.execute(select(User).join(I, I.owner_id == User.id)).all()
def s_aliased_where(session: Session):
    I = aliased(Item)
    return session.execute(select(User).where(I.owner_id == User.id)).all()
def s_subq_join(session: Session):
    sq = select(Item.owner_id).subquery()
    return session.execute(select(User).join(sq, sq.c.owner_id == User.id)).all()
def s_reassigned(session: Session):
    stmt = select(User)
    stmt = stmt.join(Item)
    return session.execute(stmt).all()
def s_reassigned_rel(session: Session):
    stmt = select(User)
    stmt = stmt.join(User.items)
    return session.execute(stmt).all()
def s_reassigned_where(session: Session):
    stmt = select(User)
    stmt = stmt.where(User.id == Item.owner_id)
    return session.execute(stmt).all()
def s_text_where(session: Session):
    return session.execute(select(User).where(text("users.id in (select owner_id from items)"))).all()
def s_colprop(session: Session):
    return session.execute(select(Report)).all()
def s_colprop_get(session: Session):
    return session.get(Report, 1)
def s_dog(session: Session):
    return session.execute(select(Dog)).all()
def s_dog_bark(session: Session):
    return session.execute(select(Dog.bark)).all()
def s_dog_id(session: Session):
    return session.execute(select(Dog.id)).all()
def s_poly(session: Session):
    p = with_polymorphic(Animal, [Dog])
    return session.execute(select(p)).all()
def s_del_where_rel(session: Session):
    session.execute(delete(User).where(User.items.any()).execution_options(synchronize_session=False))
def s_upd_from(session: Session):
    session.execute(update(User).where(User.id == Item.owner_id).values(name="z").execution_options(synchronize_session=False))


# --- legacy
def l_join_rel(session: Session):
    return session.query(User).join(User.items).all()
def l_join_target_rel(session: Session):
    return session.query(User).join(Item, User.items).all()
def l_join_m2m_target(session: Session):
    return session.query(User).join(Tag, User.tags).all()
def l_outerjoin_rel_many(session: Session):
    return session.query(User).outerjoin(User.items).outerjoin(Item.notes).all()
def l_count_joined(session: Session):
    return session.query(User).join(Item).count()
def l_text(session: Session):
    return session.query(User).filter(text("users.id in (select owner_id from items)")).all()
def l_text_order(session: Session):
    return session.query(User).order_by(text("(select max(id) from items)")).all()
def l_literal_column(session: Session):
    return session.query(User).order_by(literal_column("(select max(id) from items)")).all()
def l_col_var(session: Session):
    c = Item.owner_id
    return session.query(User).filter(User.id == c).all()
def l_var_join(session: Session):
    q = session.query(User)
    q = q.join(Item)
    return q.all()
def l_var_join2(session: Session):
    q = session.query(User)
    return q.join(Item).all()
def l_var_join_rel(session: Session):
    q = session.query(User).filter(User.id > 0)
    return q.join(User.items).filter(Item.id > 0).all()
def l_var_filter(session: Session):
    q = session.query(User)
    q = q.filter(User.id == Item.owner_id)
    return q.all()
def l_var_with_entities(session: Session):
    q = session.query(User)
    return q.with_entities(Item.id).all()
def l_var_options(session: Session):
    q = session.query(User)
    return q.options(joinedload(User.items)).all()
def l_var_delete(session: Session):
    q = session.query(User)
    q.filter(User.id == 99).delete()
def l_passed(session: Session):
    q = session.query(User)
    return helper(q).all()
def l_exists(session: Session):
    return session.query(session.query(User).filter(User.id == 1).exists()).scalar()
def l_exists2(session: Session):
    return session.query(User).filter(session.query(Item).filter(Item.owner_id == User.id).exists()).all()
def l_exists3(session: Session):
    return session.query(User).filter(exists().where(Item.owner_id == User.id)).all()
def l_select_from(session: Session):
    return session.query(Item.id).select_from(User).join(User.items).all()
def l_with_entities_drop(session: Session):
    return session.query(User).filter(User.id > 0).with_entities(Item.id).all()
def l_with_entities_join(session: Session):
    return session.query(User).join(Item).with_entities(Item.id).all()
def l_with_entities_func(session: Session):
    return session.query(User).with_entities(func.count()).all()
def l_add_columns(session: Session):
    return session.query(User).add_columns(Item.id).all()
def l_add_entity(session: Session):
    return session.query(User).add_entity(Item).all()
def l_from_self_union(session: Session):
    return session.query(User.id).union(session.query(Item.id)).all()
def l_colprop(session: Session):
    return session.query(Report).all()
def l_colprop_attr(session: Session):
    return session.query(Report.n).all()
def l_colprop_count(session: Session):
    return session.query(Report).count()
def l_colprop_id(session: Session):
    return session.query(Report.id).all()
def l_dog(session: Session):
    return session.query(Dog).all()
def l_dog_bark(session: Session):
    return session.query(Dog.bark).all()
def l_dog_delete(session: Session):
    session.query(Dog).filter(Dog.id == 9).delete(synchronize_session=False)
def l_dog_update(session: Session):
    session.query(Dog).filter(Dog.id == 9).update({Dog.bark: 2}, synchronize_session=False)
def l_dog_update_parent(session: Session):
    session.query(Dog).update({Dog.kind: "d"}, synchronize_session=False)
def l_update_str(session: Session):
    session.query(User).update({"name": "q"})
def l_update_subq(session: Session):
    session.query(User).update({User.name: select(func.max(Item.title)).scalar_subquery()}, synchronize_session=False)
def l_delete_rel(session: Session):
    session.query(User).filter(User.items.any()).delete(synchronize_session=False)
def l_count_fn(session: Session):
    return session.query(func.count("*")).select_from(User).scalar()
def l_count_filter(session: Session):
    return session.query(func.count()).filter(User.id > 0).scalar()
def l_order_rel(session: Session):
    return session.query(User.id).filter(User.id == Item.owner_id).order_by(Item.title.desc()).all()
def l_filter_join_col(session: Session):
    return session.query(User).join(Item, and_(Item.owner_id == User.id, Item.notes.any())).all()
def l_contains_eager(session: Session):
    return session.query(User).join(User.items).options(contains_eager(User.items)).all()
def l_distinct_col(session: Session):
    return session.query(distinct(Item.owner_id), User.id).all()
def l_label(session: Session):
    return session.query(User.id.label("x"), func.max(Item.id).label("y")).all()
def l_loop(session: Session):
    for u in session.query(User).filter(User.id > 0):
        print(u.id)
def l_index(session: Session):
    return session.query(User)[0:3]
def l_get(session: Session):
    return session.query(Item).get(1)
def l_lazy(session: Session):
    return [i.owner.name for i in session.query(Item).all()]
def l_begin_nested(session: Session):
    with session.no_autoflush:
        return session.query(User).first()
def l_scalar_value(session: Session):
    return session.query(User).filter(User.id == session.query(func.max(Item.owner_id)).scalar()).all()
def l_shadow(session: Session):
    User = Item
    return session.query(User).all()
def l_param_model(session: Session, model=None):
    return session.query(model or User).all()
def l_ternary(session: Session, flag=True):
    return session.query(User if flag else Item).all()
def l_star(session: Session):
    cols = [User.id, Item.id]
    return session.query(*cols).all()
def l_table_col(session: Session):
    return session.query(User.__table__.c.id).all()
def l_table(session: Session):
    return session.query(User.__table__).all()
def l_cte(session: Session):
    c = session.query(Item.owner_id).cte("c")
    return session.query(User).join(c, c.c.owner_id == User.id).all()
def helper(q):
    return q.join(Item)
