_ns = {}
exec("LIMIT = 3", _ns)
VERSION = eval("'1.' + str(LIMIT)", {"LIMIT": _ns["LIMIT"]})
