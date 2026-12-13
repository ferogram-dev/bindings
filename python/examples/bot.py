"""Echo and button bot.

    FG_API_ID=12345 FG_API_HASH=abc FG_BOT_TOKEN=123:ABC python3 bot.py

Set FEROGRAM_LIB to the native library if it is not bundled.
"""
import os

from ferogram_ffi import Client

bot = Client(
    int(os.environ["FG_API_ID"]),
    os.environ["FG_API_HASH"],
    bot_token=os.environ["FG_BOT_TOKEN"],
    session="bot.session",
)


@bot.on_message(command="start")
def start(msg):
    msg.reply("Pick one:", buttons=[[{"text": "Yes", "data": "yes"}, {"text": "No", "data": "no"}]])


@bot.on_callback_query
def picked(q):
    q.answer("You picked " + q.data)
    q.edit("You picked: " + q.data)


@bot.on_message(private=True)
def echo(msg):
    if msg.text and not msg.text.startswith("/"):
        msg.reply(msg.text)


bot.run()
