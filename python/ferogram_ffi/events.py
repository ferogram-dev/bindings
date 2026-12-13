class Update:
    """A JSON update with attribute access. `.raw` is the original dict."""

    def __init__(self, client, data):
        self._client = client
        self.raw = data

    def __getattr__(self, name):
        try:
            return self.raw[name]
        except KeyError:
            raise AttributeError(name) from None

    def __repr__(self):
        return f"{type(self).__name__}({self.raw!r})"


class Message(Update):
    def reply(self, text, **options):
        return self._client.send_message(self.chat_id, text, reply_to=self.id, **options)

    def respond(self, text, **options):
        return self._client.send_message(self.chat_id, text, **options)

    def edit(self, text, **options):
        return self._client.edit_message(self.chat_id, self.id, text, **options)

    def delete(self, revoke=True):
        return self._client.delete_messages([self.id], peer=self.chat_id, revoke=revoke)

    def forward_to(self, peer, **options):
        return self._client.forward_messages(peer, self.chat_id, [self.id], **options)


class CallbackQuery(Update):
    @property
    def data(self):
        d = self.raw.get("data")
        return d.get("text") if d else None

    def answer(self, text=None, alert=False):
        return self._client.answer_callback(self.query_id, text, alert)

    def edit(self, text, **options):
        return self._client.edit_message(self.chat_id, self.message_id, text, **options)


WRAPPERS = {
    "new_message": Message,
    "message_edited": Message,
    "callback_query": CallbackQuery,
}


def wrap(client, data):
    return WRAPPERS.get(data.get("type"), Update)(client, data)
