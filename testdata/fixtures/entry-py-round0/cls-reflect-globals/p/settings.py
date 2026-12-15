for _name, _value in (("COLOR", "blue"), ("SIZE", 3)):
    globals()[_name] = _value
vars()["DEBUG"] = False
globals().update({"MODE": "fast"})
LEVEL = globals().get("SIZE", 0)
