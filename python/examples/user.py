"""User account: logs in on the terminal, then sends and reads messages.

    FG_API_ID=12345 FG_API_HASH=abc python3 user.py
"""
import os

from ferogram_ffi import Client

with Client(int(os.environ["FG_API_ID"]), os.environ["FG_API_HASH"], session="me.session") as app:
    me = app.start()
    print("signed in as", me["first_name"])
    app.send_message("me", "hello from ferogram")
    for m in app.get_history("me", limit=3):
        print(m.id, m.text)
