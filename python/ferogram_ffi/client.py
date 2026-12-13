import ctypes
import getpass
import json
import re
import traceback

from . import _api
from ._ffi import FG_TIMEOUT, Buf, Native
from .errors import AuthError, FerogramError
from .events import Message, wrap


def _drop_none(args):
    return {k: v for k, v in args.items() if v is not None}


def _value(v, prompt, secret=False):
    if callable(v):
        return v()
    if v is not None:
        return v
    return getpass.getpass(prompt) if secret else input(prompt)


class Client:
    """Telegram client.

        bot = Client(api_id, api_hash, bot_token="123:ABC", session="bot.session")

        @bot.on_message(command="start")
        def start(msg):
            msg.reply("hello")

        bot.run()
    """

    def __init__(self, api_id, api_hash, *, session=None, session_string=None,
                 bot_token=None, lib=None, **config):
        self._native = Native(lib)
        self._bot_token = bot_token
        self._handlers = []
        self._connected = False
        cfg = {"api_id": int(api_id), "api_hash": api_hash, **config}
        if session:
            cfg["session_path"] = session
        if session_string:
            cfg["session_string"] = session_string
        self._handle = ctypes.c_void_p()
        self._native.check(self._native.lib.fg_client_new(
            json.dumps(cfg).encode(), ctypes.byref(self._handle)))
        for name, ns in _api.build(self).items():
            setattr(self, name, ns)

    # connection

    def connect(self):
        if not self._connected:
            self._native.check(self._native.lib.fg_connect(self._handle))
            self._connected = True

    def close(self):
        handle, self._handle = self._handle, None
        if handle:
            self._native.lib.fg_shutdown(handle)
            self._native.lib.fg_client_free(handle)
        self._connected = False

    def __enter__(self):
        self.connect()
        return self

    def __exit__(self, *exc):
        self.close()

    # calls

    def call(self, method, /, args=None, **kwargs):
        """Call a method by name; None arguments are dropped. Returns parsed JSON."""
        payload = _drop_none({**(args or {}), **kwargs})
        out = Buf()
        n = self._native
        n.check(n.lib.fg_call(self._handle, method.encode(), json.dumps(payload).encode(),
                              ctypes.byref(out)))
        return n.take_json(out)

    def invoke(self, request):
        """Send serialized TL bytes, get the raw TL reply."""
        out = Buf()
        n = self._native
        n.check(n.lib.fg_invoke(self._handle, request, len(request), ctypes.byref(out)))
        return n.take_bytes(out)

    def encode(self, function, /, **args):
        """Serialize a TL function to bytes without a connection."""
        out = Buf()
        n = self._native
        payload = json.dumps({"_": function, **_drop_none(args)}).encode()
        n.check(n.lib.fg_tl_encode(payload, ctypes.byref(out)))
        return n.take_bytes(out)

    def decode(self, function, data):
        out = Buf()
        n = self._native
        n.check(n.lib.fg_tl_decode(function.encode(), data, len(data), ctypes.byref(out)))
        return n.take_json(out)

    # login

    def is_authorized(self):
        return self.call("is_authorized")["authorized"]

    def start(self, *, bot_token=None, phone=None, code=None, password=None):
        """Connect and log in. Prompts on the terminal for anything not given.

        `phone`, `code` and `password` may be values or callables. A code of "r"
        asks Telegram to resend it.
        """
        self.connect()
        if self.is_authorized():
            return self.get_me()
        token = bot_token or self._bot_token
        if token:
            self.call("bot_sign_in", token=token)
            return self.get_me()
        result = self.call("request_login_code", phone=_value(phone, "phone: "))
        while result["status"] == "code_required":
            entered = str(_value(code, "code (r = resend): ")).strip()
            if entered.lower() == "r":
                result = self.call("resend_code")
                continue
            try:
                result = self.call("sign_in", code=entered)
            except AuthError as e:
                print(e.message)
                code = None
                continue
            break
        while result["status"] == "password_required":
            hint = result.get("hint")
            prompt = f"2FA password{f' (hint: {hint})' if hint else ''}: "
            try:
                result = self.call("check_password", password=_value(password, prompt, True))
            except AuthError as e:
                print(e.message)
                password = None
        return self.get_me()

    def get_me(self):
        return self.call("get_me")

    def export_session_string(self):
        return self.call("export_session_string")["session"]

    def save_session(self):
        self.call("save_session")

    def sign_out(self):
        return self.call("sign_out")["signed_out"]

    # messages

    def send_message(self, peer, text, **options):
        return Message(self, self.call("send_message", peer=peer, text=text, **options))

    def send_file(self, peer, path, caption=None, **options):
        return Message(self, self.call("send_file", peer=peer, path=str(path),
                                       caption=caption, **options))

    def edit_message(self, peer, message_id, text, **options):
        return self.call("edit_message", peer=peer, message_id=message_id, text=text, **options)

    def delete_messages(self, ids, *, peer=None, revoke=True):
        return self.call("delete_messages", ids=list(ids), peer=peer, revoke=revoke)

    def forward_messages(self, to, from_peer, ids, **options):
        r = self.call("forward_messages", to=to, ids=list(ids), **{"from": from_peer}, **options)
        return [Message(self, m) for m in r["messages"]]

    def get_history(self, peer, limit=20, **options):
        r = self.call("get_history", peer=peer, limit=limit, **options)
        return [Message(self, m) for m in r["messages"]]

    def get_messages(self, peer, ids):
        r = self.call("get_messages", peer=peer, ids=list(ids))
        return [Message(self, m) for m in r["messages"]]

    def answer_callback(self, query_id, text=None, alert=False):
        return self.call("answer_callback", query_id=query_id, text=text, alert=alert)["answered"]

    def resolve_peer(self, peer):
        return self.call("resolve_peer", peer=peer)

    # updates

    def next_update(self, timeout=5.0):
        """Next update wrapped in an event object, or None on timeout."""
        out = Buf()
        n = self._native
        rc = n.check(n.lib.fg_next_update(self._handle, int(timeout * 1000), ctypes.byref(out)))
        return None if rc == FG_TIMEOUT else wrap(self, n.take_json(out))

    def on_message(self, func=None, *, command=None, pattern=None, private=None,
                   outgoing=False, edited=False):
        regex = re.compile(pattern) if pattern else None
        types = {"new_message", "message_edited"} if edited else {"new_message"}

        def match(m):
            if m.raw["outgoing"] and not outgoing:
                return False
            if private is not None and (m.chat_type == "private") != private:
                return False
            text = m.text or ""
            if command and not re.match(rf"^/{re.escape(command)}(@\w+)?(\s|$)", text):
                return False
            return regex.search(text) is not None if regex else True

        return self._register(types, match, func)

    def on_callback_query(self, func=None, *, data=None):
        def match(q):
            return data is None or q.data == data

        return self._register({"callback_query"}, match, func)

    def on_update(self, *types, func=None):
        return self._register(set(types), lambda u: True, func)

    def _register(self, types, match, func):
        def add(f):
            self._handlers.append((types, match, f))
            return f

        return add(func) if func else add

    def dispatch(self, update):
        for types, match, handler in self._handlers:
            if update.raw["type"] in types and match(update):
                try:
                    handler(update)
                except Exception:
                    traceback.print_exc()

    def run(self, *, poll=1.0):
        """Log in if needed, then dispatch updates until interrupted."""
        self.start()
        try:
            while True:
                try:
                    update = self.next_update(poll)
                except FerogramError as e:
                    if e.code == -7:
                        break
                    raise
                if update is not None:
                    self.dispatch(update)
        except KeyboardInterrupt:
            pass
        finally:
            self.close()
