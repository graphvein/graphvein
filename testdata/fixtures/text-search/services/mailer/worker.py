"""Sends a mail for every order."""

SUBSCRIBE = "orders.created"


class Outbox:
    def save(self, mail):
        return mail

    def run(self):
        return self.save("first")


class Retry:
    def run(self):
        return 1


class Digest:
    def run(self):
        return 2


class Bounce:
    def run(self):
        return 3


class Report:
    def run(self):
        return 4


class Cleanup:
    def run(self):
        return 5


def handle_message(topic, body):
    if topic == SUBSCRIBE:
        return Outbox().save(body)
