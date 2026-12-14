import asyncio
import contextlib
import inspect
import io
import unittest

from ferogram_ffi import (CallbackQuery, Client, Message, NotConnectedError, RpcError,
                          Update, _api)
from ferogram_ffi.aio import AsyncClient
from ferogram_ffi.client import _drop_none
from ferogram_ffi.events import wrap

MESSAGE = {"type": "new_message", "id": 5, "chat_id": 77, "chat_type": "private",
           "sender_id": 77, "text": "/start now", "date": 1, "outgoing": False, "raw": {}}


def recorder(replies=None):
    client = Client(1, "hash")
    calls = []

    def call(method, /, args=None, **kwargs):
        calls.append((method, _drop_none({**(args or {}), **kwargs})))
        return (replies or {}).get(method, {"type": "message", "id": 9, "chat_id": 77,
                                           "outgoing": True, "text": "x"})

    client.call = call
    return client, calls


class NativeTests(unittest.TestCase):
    def test_library_answers_offline(self):
        c = Client(1, "hash")
        self.assertGreater(c.call("tl_info")["functions"], 800)
        with self.assertRaises(NotConnectedError):
            c.call("get_me")
        c.close()

    def test_encode_and_decode(self):
        c = Client(1, "hash")
        self.assertEqual(len(c.encode("users.getUsers", id=["inputUserSelf"])), 16)
        self.assertIs(c.decode("account.checkUsername", bytes.fromhex("b5757299")), True)
        c.close()

    def test_bad_config(self):
        with self.assertRaises(Exception):
            Client(0, "hash")


class GeneratedApiTests(unittest.TestCase):
    def test_namespaces_and_layer(self):
        c, _ = recorder()
        self.assertEqual(_api.LAYER, Client(1, "hash").call("tl_info")["layer"])
        for name in ("messages", "users", "channels", "account", "tl"):
            self.assertTrue(hasattr(c, name), name)

    def test_arguments_reach_the_right_method(self):
        c, calls = recorder()
        c.messages.get_history("@telegram", 3)
        method, args = calls[0]
        self.assertEqual(method, "messages.getHistory")
        self.assertEqual(args["peer"], "@telegram")
        self.assertEqual(args["limit"], 3)
        self.assertEqual(args["offset_id"], 0)

    def test_optional_parameters_are_keyword_only(self):
        c, calls = recorder()
        params = inspect.signature(c.messages.send_message).parameters
        self.assertEqual(params["silent"].kind, inspect.Parameter.KEYWORD_ONLY)
        self.assertIsNone(params["silent"].default)
        c.messages.send_message("@x", "hi", silent=True)
        self.assertEqual(calls[0][1], {"peer": "@x", "message": "hi", "silent": True})

    def test_python_keywords_are_renamed(self):
        for ns in _api.build(object()).values():
            for name, fn in inspect.getmembers(ns, inspect.isfunction):
                for p in inspect.signature(fn).parameters:
                    self.assertFalse(__import__("keyword").iskeyword(p), (name, p))


class FriendlyTests(unittest.TestCase):
    def test_send_message_returns_message(self):
        c, calls = recorder()
        m = c.send_message("me", "hi", silent=True)
        self.assertIsInstance(m, Message)
        self.assertEqual(calls[0], ("send_message", {"peer": "me", "text": "hi", "silent": True}))

    def test_reply_quotes_and_respond_does_not(self):
        c, calls = recorder()
        m = wrap(c, MESSAGE)
        m.reply("a")
        m.respond("b")
        self.assertEqual(calls[0][1]["reply_to"], 5)
        self.assertNotIn("reply_to", calls[1][1])
        self.assertEqual(calls[0][1]["peer"], 77)

    def test_edit_delete_forward(self):
        c, calls = recorder({"forward_messages": {"messages": [{"type": "message", "id": 1}]}})
        m = wrap(c, MESSAGE)
        m.edit("new")
        m.delete()
        out = m.forward_to("@other")
        self.assertEqual(calls[0], ("edit_message", {"peer": 77, "message_id": 5, "text": "new"}))
        self.assertEqual(calls[1][1], {"ids": [5], "peer": 77, "revoke": True})
        self.assertEqual(calls[2][1]["from"], 77)
        self.assertIsInstance(out[0], Message)

    def test_callback_query(self):
        c, calls = recorder({"answer_callback": {"answered": True}})
        q = wrap(c, {"type": "callback_query", "query_id": 3, "chat_id": 77, "message_id": 8,
                     "data": {"base64": "eQ==", "text": "y"}})
        self.assertIsInstance(q, CallbackQuery)
        self.assertEqual(q.data, "y")
        self.assertTrue(q.answer("ok"))
        q.edit("done")
        self.assertEqual(calls[0][1], {"query_id": 3, "text": "ok", "alert": False})
        self.assertEqual(calls[1][1]["message_id"], 8)

    def test_unknown_update_is_generic(self):
        c, _ = recorder()
        u = wrap(c, {"type": "raw", "name": "updateX"})
        self.assertIs(type(u), Update)
        self.assertEqual(u.name, "updateX")
        with self.assertRaises(AttributeError):
            u.missing


class DispatchTests(unittest.TestCase):
    def run_handlers(self, **filters):
        c, _ = recorder()
        hits = []
        c.on_message(lambda m: hits.append(m.id), **filters)
        return c, hits

    def test_command_filter(self):
        c, hits = self.run_handlers(command="start")
        c.dispatch(wrap(c, MESSAGE))
        c.dispatch(wrap(c, {**MESSAGE, "id": 6, "text": "/startx"}))
        c.dispatch(wrap(c, {**MESSAGE, "id": 7, "text": "/start@bot"}))
        self.assertEqual(hits, [5, 7])

    def test_pattern_private_and_outgoing(self):
        c, hits = self.run_handlers(pattern=r"^hel+o", private=True)
        c.dispatch(wrap(c, {**MESSAGE, "id": 1, "text": "hello"}))
        c.dispatch(wrap(c, {**MESSAGE, "id": 2, "text": "hello", "chat_type": "group"}))
        c.dispatch(wrap(c, {**MESSAGE, "id": 3, "text": "hello", "outgoing": True}))
        self.assertEqual(hits, [1])

    def test_callback_and_generic_handlers(self):
        c, _ = recorder()
        seen = []
        c.on_callback_query(lambda q: seen.append(("yes", q.data)), data="y")
        c.on_callback_query(lambda q: seen.append(("any", q.data)))
        c.on_update("raw", func=lambda u: seen.append(("raw", u.name)))
        c.dispatch(wrap(c, {"type": "callback_query", "data": {"text": "y"}}))
        c.dispatch(wrap(c, {"type": "callback_query", "data": {"text": "n"}}))
        c.dispatch(wrap(c, {"type": "raw", "name": "u"}))
        self.assertEqual(seen, [("yes", "y"), ("any", "y"), ("any", "n"), ("raw", "u")])

    def test_handler_errors_do_not_stop_dispatch(self):
        c, _ = recorder()
        hits = []

        def bad(m):
            raise ValueError("boom")

        c.on_message(bad)
        c.on_message(lambda m: hits.append(m.id))
        with contextlib.redirect_stderr(io.StringIO()):
            c.dispatch(wrap(c, MESSAGE))
        self.assertEqual(hits, [5])

    def test_decorator_forms(self):
        c, _ = recorder()

        @c.on_message
        def plain(m):
            pass

        @c.on_message(command="x")
        def with_filter(m):
            pass

        self.assertTrue(callable(plain) and callable(with_filter))
        self.assertEqual(len(c._handlers), 2)


class AbiTests(unittest.TestCase):
    def test_matching_version_is_accepted_and_a_mismatch_is_not(self):
        from ferogram_ffi._ffi import check_abi

        check_abi(1)
        with self.assertRaises(RuntimeError) as ctx:
            check_abi(2)
        self.assertIn("matching ferogram-ffi", str(ctx.exception))

    def test_loaded_library_reports_the_expected_version(self):
        from ferogram_ffi._ffi import EXPECTED_ABI, Native

        self.assertEqual(Native().lib.fg_abi_version(), EXPECTED_ABI)


class ErrorTests(unittest.TestCase):
    def test_flood_wait(self):
        e = RpcError(-3, "RPC 420: FLOOD_WAIT (value: 30)", 420)
        self.assertEqual(e.flood_wait, 30)
        self.assertIsNone(RpcError(-3, "RPC 400: PEER_ID_INVALID", 400).flood_wait)


class AsyncTests(unittest.TestCase):
    def test_async_client(self):
        async def main():
            ac = AsyncClient(1, "hash")
            info = await ac.call("tl_info")
            self.assertGreater(info["functions"], 800)
            with self.assertRaises(NotConnectedError):
                await ac.messages.get_history("@x", 1)
            self.assertEqual(len(await ac.encode("users.getUsers", id=["inputUserSelf"])), 16)

        asyncio.run(main())


if __name__ == "__main__":
    unittest.main()
