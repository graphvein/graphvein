class Bot:
    def command(self):
        return lambda f: f

    def tool(self):
        return lambda f: f


bot = Bot()


@bot.command()
def hello():
    pass


@bot.tool()
def wave():
    pass
