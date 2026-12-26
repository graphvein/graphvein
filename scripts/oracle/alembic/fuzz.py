"""Random Alembic sets for the oracle (docs/extract/schema-alembic.md, "Oracle").

Writes a fixture root of synthetic revision sets for run.py: programs of
audited operations, plain and in batch blocks, with column and table guards,
if_exists and if_not_exists, and calls written as a returned or printed
value. The text depends on the seed alone. Usage:

    python -I fuzz.py <root> <seed> <sets> <linear|fork>

linear chains two to five revisions; fork has two parallel revisions and a
merge (rows AL-K1 and AL-O10 are what these sets check). A set that a
dialect refuses part-way is compared up to there.
"""
import copy
import os
import random
import shutil
import sys

ROOT, SEED, COUNT, SHAPE = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]), sys.argv[4]
R = random.Random(SEED)
INT, STR = "sa.Integer()", "sa.String(9)"
ENV = "from alembic import context\n\ncontext.configure(target_metadata=None)\n"


def column(state, table, name, extra=True):
    kind = R.choice([INT, STR])
    args = [repr(name), kind]
    held = state[table]
    if extra and R.random() < 0.25:
        targets = [t for t in state if t != table]
        if targets:
            kind = args[1] = INT
            rule = ', ondelete="CASCADE"' if R.random() < 0.4 else ""
            args.append('sa.ForeignKey("%s.id"%s)' % (R.choice(targets), rule))
    held["columns"][name] = kind
    if R.random() < 0.3:
        args.append("nullable=" + R.choice(["True", "False"]))
    flag = R.random()
    if extra and flag < 0.12:
        args.append("unique=True")
        held["unique"].add(name)
        if R.random() < 0.3:
            args.append("index=True")
    elif extra and flag < 0.24:
        args.append("index=True")
    return "sa.Column(%s)" % ", ".join(args)


def create(state, names):
    table = names.pop(0)
    state[table] = {"columns": {}, "constraints": [], "indexes": [], "unique": set()}
    if R.random() < 0.7:
        args = ['sa.Column("id", sa.Integer(), primary_key=True)']
    else:
        args = ['sa.Column("id", sa.Integer()%s)' % R.choice(["", ", nullable=False"]), 'sa.PrimaryKeyConstraint("id", name="pk_%s")' % table]
    args += [column(state, table, c) for c in R.sample("abcde", R.randint(1, 4))]
    held = state[table]
    if R.random() < 0.35 and (not held["unique"] or R.random() < 0.2):
        own = [c for c in held["columns"] if c != "id"]
        cols = R.sample(own, 1 if R.random() < 0.6 or len(own) < 2 else 2)
        name = "uq_%s_%s" % (table, cols[0])
        args.append('sa.UniqueConstraint(%s, name="%s")' % (", ".join(map(repr, cols)), name))
        held["constraints"].append(name)
        held["unique"].add("*")
    held["columns"]["id"] = INT
    return ['op.create_table("%s", %s%s)' % (table, ", ".join(args), ", if_not_exists=True" if R.random() < 0.1 else "")]


def operation(state, table, batch, serial):
    """One operation on a held table; batch is the block's name or None."""
    head = "%s." % batch if batch else "op."
    named = "" if batch else '"%s", ' % table
    held = state[table]
    columns = held["columns"]
    free = [c for c in "abcdefgh" if c not in columns]
    own = [c for c in columns if c != "id"]
    kind = R.choice(["add", "add", "drop", "rename", "rename", "nullable", "type", "index", "drop_index", "unique", "drop_unique", "foreign_key"])
    if kind == "add" and free:
        return "%sadd_column(%s%s)" % (head, named, column(state, table, R.choice(free), False))
    if not own:
        return None
    name = R.choice(own)
    if kind == "drop":
        del columns[name]
        return '%sdrop_column(%s"%s")' % (head, named, name)
    if kind == "rename" and free:
        to = R.choice(free)
        columns[to] = columns.pop(name)
        return '%salter_column(%s"%s", new_column_name="%s", existing_type=%s)' % (head, named, name, to, columns[to])
    if kind == "nullable":
        return '%salter_column(%s"%s", nullable=%s, existing_type=%s)' % (head, named, name, R.choice(["True", "False"]), columns[name])
    if kind == "type":
        was, columns[name] = columns[name], "sa.String(20)"
        return '%salter_column(%s"%s", type_=sa.String(20), existing_type=%s, existing_nullable=%s)' % (head, named, name, was, R.choice(["True", "False"]))
    if kind == "index":
        cols = R.sample(own, min(len(own), R.choice([1, 1, 2])))
        shared = not batch and R.random() < 0.15
        index = "ix_shared" if shared else "ix_%s_%s" % (table, serial)
        if not shared:
            held["indexes"].append(index)
        options = (", unique=True" if R.random() < 0.3 else "") + (", if_not_exists=True" if shared or not batch and R.random() < 0.1 else "")
        return '%screate_index("%s", %s%r%s)' % (head, index, named, cols, options)
    if kind == "drop_index":
        if not batch and R.random() < 0.15:
            return 'op.drop_index("ix_shared", table_name="%s", if_exists=True)' % table
        if held["indexes"]:
            index = held["indexes"].pop()
            options = "" if batch or R.random() < 0.3 else ', table_name="%s"' % table
            return '%sdrop_index("%s"%s%s)' % (head, index, options, ", if_exists=True" if not batch and R.random() < 0.2 else "")
    if kind == "unique" and not held["unique"] and not held["constraints"]:
        held["unique"].add("*")
        constraint = "uqx_%s_%s" % (table, serial)
        held["constraints"].append(constraint)
        return '%screate_unique_constraint("%s", %s["%s"])' % (head, constraint, named, name)
    if kind == "drop_unique" and held["constraints"]:
        return '%sdrop_constraint("%s", %s%s)' % (head, held["constraints"].pop(), named, 'type_="unique"')
    if kind == "foreign_key":
        ints = [c for c in own if columns[c] == INT]
        if ints:
            return '%screate_foreign_key("fkx_%s_%s", %s"%s", ["%s"], ["id"])' % (head, table, serial, named, R.choice(list(state)), R.choice(ints))
    return None


def wrapped(line):
    """The same call as a printed or assigned value."""
    pick = R.random()
    if line.startswith("op.") and pick < 0.05:
        return "print(%s)" % line
    if line.startswith("op.") and pick < 0.1:
        return "done = (%s, 1)" % line
    return line


def revision(state, names, serial):
    body = []
    for _ in range(R.randint(1, 4)):
        serial[0] += 1
        pick = R.random()
        if (pick < 0.25 or not state) and names:
            body += create(state, names)
            continue
        if not state:
            break
        table = R.choice(list(state))
        if pick < 0.31 and names:
            to = names.pop(0)
            state[to] = state.pop(table)
            body.append('op.rename_table("%s", "%s")' % (table, to))
        elif pick < 0.36 and len(state) > 1:
            del state[table]
            body.append('op.drop_table("%s"%s)' % (table, ", if_exists=True" if R.random() < 0.3 else ""))
        elif pick < 0.4:
            other = R.choice(["t1", "t2", "t3", "t4", "t5"])
            if other not in state:
                body.append('op.drop_table("%s", if_exists=True)' % other)
        elif pick < 0.8:
            lines = [operation(state, table, "b", "%d%d" % (serial[0], i)) for i in range(R.randint(1, 3))]
            lines = ["    " + line for line in lines if line]
            if lines:
                option = R.choice(["", "", "", ', recreate="always"', ', recreate="never"'])
                body.append('with op.batch_alter_table("%s"%s) as b:' % (table, option))
                body += lines
        elif pick < 0.86:
            name = R.choice(list(state[table]["columns"]) + ["zz"])
            body.append("insp = sa.inspect(op.get_bind())")
            body.append('cols = [x["name"] for x in insp.get_columns("%s")]' % table)
            body.append('if "%s" not in cols:' % name)
            body.append('    op.add_column("%s", sa.Column("%s", sa.Integer()))' % (table, name))
            state[table]["columns"].setdefault(name, INT)
        elif pick < 0.9:
            line = operation(copy.deepcopy(state) if R.random() < 0.5 else state, table, None, str(serial[0]))
            if line:
                asked = R.choice(list(state) + ["t9"])
                body.append('if %ssa.inspect(op.get_bind()).has_table("%s"):' % (R.choice(["", "not "]), asked))
                body.append("    " + line)
        else:
            line = operation(state, table, None, str(serial[0]))
            if line:
                body.append(wrapped(line))
    if body and body[-1].startswith("op.") and R.random() < 0.1:
        body[-1] = "return " + body[-1]
    return body or ["pass"]


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def add(home, name, parents, body):
    down = "None" if not parents else repr(parents[0]) if len(parents) == 1 else repr(tuple(parents))
    lines = "".join("    %s\n" % line for line in body)
    write(os.path.join(home, "migrations", "versions", name + ".py"),
          'import sqlalchemy as sa\nfrom alembic import op\n\nrevision = "%s"\ndown_revision = %s\n\n\ndef upgrade():\n%s\n\ndef downgrade():\n    pass\n' % (name, down, lines))


def main():
    shutil.rmtree(ROOT, ignore_errors=True)
    for n in range(COUNT):
        home = os.path.join(ROOT, "%s%d_%d" % (SHAPE, SEED, n))
        write(os.path.join(home, "alembic.ini"), "[alembic]\nscript_location = %(here)s/migrations\n")
        write(os.path.join(home, "migrations", "env.py"), ENV)
        state, names, serial = {}, ["t%d" % i for i in range(1, 8)], [0]
        add(home, "r0", [], revision(state, names, serial))
        if SHAPE == "fork":
            add(home, "r1", ["r0"], revision(state, names, serial))
            other, rest = copy.deepcopy(state), names[1:]
            add(home, "ra", ["r1"], revision(state, names, serial))
            add(home, "rb", ["r1"], revision(other, rest, serial))
            both = {k: v for k, v in state.items() if k in other} or state
            add(home, "rm", ["ra", "rb"], revision(both, names, serial) if R.random() < 0.5 else ["pass"])
        else:
            for i in range(1, R.randint(2, 5)):
                add(home, "r%d" % i, ["r%d" % (i - 1)], revision(state, names, serial))


main()
