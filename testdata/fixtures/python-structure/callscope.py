"""Names a function binds itself (T154): run() and A.go() of this module
return 1, everything else 2. Only the functions named right_* call them."""


def run():
    return 1


def two():
    return 2


class Two:
    def go(self):
        return 2


def lambda_parameter():
    return (lambda run: run())(two)


def lambda_starred():
    return (lambda *run, **kw: run[0]() if run else run())(two)


def capture(v=(two, 0)):
    match v:
        case [run, _]:
            return run()


def capture_as(v=two):
    match v:
        case object() as run:
            return run()


def capture_rest(v=(1,)):
    match v:
        case [1, *run]:
            return 2 if not run else run()


def capture_mapping():
    match {"a": 1, "k": two}:
        case {"a": 1, "k": run}:
            return run()


def starred(v=(0, two)):
    a, *run = v
    return 2 if run else run()


class A:
    def go(self):
        return 1

    def self_parameter(self, other=Two()):
        return (lambda self: self.go())(other)

    def self_capture(self, other=Two()):
        match other:
            case Two() as self:
                return self.go()

    def right_self(self):
        return (lambda x: self.go())(0)


def right_default():
    return (lambda run=run(): run)()


def right_after():
    f = lambda run: run
    return f(run())


def right_class_pattern(v=Two()):
    match v:
        case Two(run=2):
            return 2
        case Two():
            return run()
