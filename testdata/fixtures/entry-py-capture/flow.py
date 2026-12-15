import click


@click.group()
def cli():
    pass


def statements(items, flag):
    global counter
    for item in items:
        if item is None:
            continue
        elif item == 0:
            break
        else:
            counter += 1
    else:
        cli.add_command(done)
    while flag:
        flag = step(flag)
    else:
        cli.add_command(drained)
    try:
        risky()
    except (KeyError, ValueError) as exc:
        report(exc)
    except Exception:
        raise
    else:
        cli.add_command(clean)
    finally:
        cleanup()
    with open_db() as db, lock():
        db.write()
    match items:
        case [first, *rest] if rest:
            cli.add_command(first)
        case {"name": name}:
            return name
        case Point(x=0) | Origin():
            pass
        case _:
            raise ValueError("no") from None
    assert flag, describe(flag)
    del items[0], flag
    return counter


def nested():
    value = 1

    def inner():
        nonlocal value
        value += 1
        return value

    return inner


if __name__ == "__main__":
    cli()
