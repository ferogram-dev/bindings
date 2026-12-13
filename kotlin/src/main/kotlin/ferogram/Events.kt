package ferogram

open class Update(protected val client: Client, val raw: JsonObject) {
    val type: String get() = raw.str("type") ?: ""

    operator fun get(key: String): Any? = raw[key]

    override fun toString(): String = "${this::class.java.simpleName}($raw)"
}

class Message(client: Client, raw: JsonObject) : Update(client, raw) {
    val id: Int get() = raw.int("id") ?: 0
    val chatId: Long get() = raw.long("chat_id") ?: 0L
    val chatType: String? get() = raw.str("chat_type")
    val senderId: Long? get() = raw.long("sender_id")
    val text: String get() = raw.str("text") ?: ""
    val date: Int get() = raw.int("date") ?: 0
    val outgoing: Boolean get() = raw.bool("outgoing") ?: false

    /** Sends [text] in this chat, quoting this message. */
    @JvmOverloads
    fun reply(
        text: String,
        silent: Boolean? = null,
        parseMode: String? = null,
        buttons: List<List<Button>>? = null
    ): Message = client.sendMessage(
        chatId, text, replyTo = id, silent = silent, parseMode = parseMode, buttons = buttons
    )

    /** Sends [text] in this chat without quoting. */
    @JvmOverloads
    fun respond(
        text: String,
        silent: Boolean? = null,
        parseMode: String? = null,
        buttons: List<List<Button>>? = null
    ): Message = client.sendMessage(
        chatId, text, silent = silent, parseMode = parseMode, buttons = buttons
    )

    @JvmOverloads
    fun edit(text: String, parseMode: String? = null, buttons: List<List<Button>>? = null): JsonObject =
        client.editMessage(chatId, id, text, parseMode = parseMode, buttons = buttons)

    @JvmOverloads
    fun delete(revoke: Boolean = true): JsonObject =
        client.deleteMessages(listOf(id), peer = chatId, revoke = revoke)

    fun forwardTo(peer: Any): List<Message> = client.forwardMessages(peer, chatId, listOf(id))
}

class CallbackQuery(client: Client, raw: JsonObject) : Update(client, raw) {
    val queryId: Long get() = raw.long("query_id") ?: 0L
    val chatId: Long get() = raw.long("chat_id") ?: 0L
    val userId: Long get() = raw.long("user_id") ?: 0L
    val messageId: Int get() = raw.int("message_id") ?: 0
    val data: String? get() = raw.obj("data")?.str("text")

    @JvmOverloads
    fun answer(text: String? = null, alert: Boolean = false): Boolean =
        client.answerCallback(queryId, text, alert)

    @JvmOverloads
    fun edit(text: String, parseMode: String? = null, buttons: List<List<Button>>? = null): JsonObject =
        client.editMessage(chatId, messageId, text, parseMode = parseMode, buttons = buttons)
}

internal fun wrapUpdate(client: Client, raw: JsonObject): Update = when (raw.str("type")) {
    "new_message", "message_edited" -> Message(client, raw)
    "callback_query" -> CallbackQuery(client, raw)
    else -> Update(client, raw)
}
