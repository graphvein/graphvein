import click


@click.group()
def admin():
    pass


@admin.command()
def sweep():
    print("ran sweep")


admin()
