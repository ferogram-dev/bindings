"""asyncio wrapper: every blocking method of Client becomes a coroutine."""

import asyncio
import functools

from .client import Client


def _wrap(obj):
    if callable(obj):
        @functools.wraps(obj)
        async def run(*args, **kwargs):
            return await asyncio.to_thread(obj, *args, **kwargs)

        return run
    if hasattr(obj, "__dict__") and type(obj).__module__.startswith("ferogram_ffi._api"):
        return _AsyncNamespace(obj)
    return obj


class _AsyncNamespace:
    def __init__(self, ns):
        self._ns = ns

    def __getattr__(self, name):
        return _wrap(getattr(self._ns, name))


class AsyncClient:
    def __init__(self, *args, **kwargs):
        self._client = Client(*args, **kwargs)

    def __getattr__(self, name):
        return _wrap(getattr(self._client, name))

    async def __aenter__(self):
        await self.connect()
        return self

    async def __aexit__(self, *exc):
        await self.close()

    async def updates(self, timeout=5.0):
        while True:
            update = await asyncio.to_thread(self._client.next_update, timeout)
            if update is not None:
                yield update
