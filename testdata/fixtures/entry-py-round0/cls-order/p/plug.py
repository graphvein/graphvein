import p.cli as m  # partially initialised: cli and x exist, z not yet


@m.cli.command("x")
def plug_x():
    print("ran plug_x")


@m.cli.command("z")
def early_z():
    print("ran early_z")
