package ferogram

import com.sun.jna.Pointer
import com.sun.jna.ptr.PointerByReference
import java.io.Closeable
import java.util.concurrent.CopyOnWriteArrayList
import java.util.function.Consumer

interface Caller {
    fun call(method: String, args: Map<String, Any?>): Any?
}

data class Button @JvmOverloads constructor(
    val text: String,
    val data: String? = null,
    val url: String? = null,
    val webApp: String? = null,
    val copyText: String? = null
) {
    fun toMap(): Map<String, Any?> = mapOf(
        "text" to text, "data" to data, "url" to url, "web_app" to webApp, "copy_text" to copyText
    ).filterValues { it != null }

    companion object {
        @JvmStatic fun callback(text: String, data: String) = Button(text, data = data)
        @JvmStatic fun url(text: String, url: String) = Button(text, url = url)
        @JvmStatic fun webApp(text: String, url: String) = Button(text, webApp = url)
        @JvmStatic fun copyText(text: String, copy: String) = Button(text, copyText = copy)
    }
}

internal fun asObject(v: Any?): JsonObject {
    val m = v as? Map<*, *> ?: return emptyMap()
    val out = LinkedHashMap<String, Any?>()
    for ((k, x) in m) out[k.toString()] = x
    return out
}

private const val FG_TIMEOUT = 1

private class Handler(
    val types: Set<String>,
    val match: (Update) -> Boolean,
    val fn: (Update) -> Unit
)

/**
 *     val bot = Client(apiId, apiHash, botToken = "123:ABC", session = "bot.session")
 *     bot.onMessage(command = "start") { msg -> msg.reply("hello") }
 *     bot.run()
 */
open class Client @JvmOverloads constructor(
    apiId: Int,
    apiHash: String,
    session: String? = null,
    sessionString: String? = null,
    private val botToken: String? = null,
    config: Map<String, Any?> = emptyMap(),
    libPath: String? = null
) : Caller, Closeable {
    private val lib: FgLib = NativeLib.load(libPath)
    private var handle: Pointer? = null
    @Volatile private var connected = false
    private val handlers = CopyOnWriteArrayList<Handler>()

    init {
        val cfg = LinkedHashMap<String, Any?>(config)
        cfg["api_id"] = apiId
        cfg["api_hash"] = apiHash
        if (session != null) cfg["session_path"] = session
        if (sessionString != null) cfg["session_string"] = sessionString
        val out = PointerByReference()
        ok(lib.fg_client_new(Json.stringify(cfg), out))
        handle = out.value
    }

    val nativeVersion: String get() = lib.fg_version()

    /** Every Telegram function by namespace, for example `client.api.messages.getHistory(...)`. */
    val api: Namespaces by lazy(LazyThreadSafetyMode.PUBLICATION) { Namespaces(this) }

    /** Parses one update as delivered by [nextUpdate], for tests and replayed logs. */
    fun updateFromJson(json: String): Update = wrapUpdate(this, asObject(Json.parse(json)))

    private fun ok(rc: Int): Int {
        if (rc < 0) {
            throw makeException(rc, lib.fg_last_rpc_code(), lib.fg_last_error_message())
        }
        return rc
    }

    private fun h(): Pointer = handle ?: throw IllegalStateException("client is closed")

    // connection

    open fun connect() {
        if (!connected) {
            ok(lib.fg_connect(h()))
            connected = true
        }
    }

    override fun close() {
        val p = handle ?: return
        handle = null
        connected = false
        lib.fg_shutdown(p)
        lib.fg_client_free(p)
    }

    // calls

    /** Calls a method by name. Null arguments are dropped. Returns parsed JSON. */
    override fun call(method: String, args: Map<String, Any?>): Any? {
        val out = FgBuf()
        try {
            ok(lib.fg_call(h(), method, Json.stringify(args.filterValues { it != null }), out))
            return Json.parse(out.text())
        } finally {
            lib.fg_buf_free(out)
        }
    }

    fun call(method: String, vararg args: Pair<String, Any?>): Any? = call(method, mapOf(*args))

    /** Sends serialized TL bytes and returns the raw TL reply. */
    fun invoke(request: ByteArray): ByteArray {
        val out = FgBuf()
        try {
            ok(lib.fg_invoke(h(), request, request.size.toLong(), out))
            return out.bytes()
        } finally {
            lib.fg_buf_free(out)
        }
    }

    /** Serializes a TL function without a connection. */
    @JvmOverloads
    fun encode(function: String, args: Map<String, Any?> = emptyMap()): ByteArray {
        val out = FgBuf()
        try {
            val payload = LinkedHashMap<String, Any?>()
            payload["_"] = function
            payload.putAll(args.filterValues { it != null })
            ok(lib.fg_tl_encode(Json.stringify(payload), out))
            return out.bytes()
        } finally {
            lib.fg_buf_free(out)
        }
    }

    fun decode(function: String, data: ByteArray): Any? {
        val out = FgBuf()
        try {
            ok(lib.fg_tl_decode(function, data, data.size.toLong(), out))
            return Json.parse(out.text())
        } finally {
            lib.fg_buf_free(out)
        }
    }

    // login

    fun isAuthorized(): Boolean = asObject(call("is_authorized")).bool("authorized") == true

    fun botSignIn(token: String): JsonObject = asObject(call("bot_sign_in", "token" to token))

    fun requestLoginCode(phone: String): JsonObject =
        asObject(call("request_login_code", "phone" to phone))

    /** Asks Telegram to send the login code again. Call [requestLoginCode] first. */
    @JvmOverloads
    fun resendCode(reason: String? = null): JsonObject =
        asObject(call("resend_code", mapOf("reason" to reason)))

    /** A wrong code throws [AuthException] and can be retried. */
    fun signIn(code: String): JsonObject = asObject(call("sign_in", "code" to code))

    /** Continues a login started elsewhere, with the values from [requestLoginCode]. */
    fun signInWith(phone: String, phoneCodeHash: String, code: String): JsonObject =
        asObject(call("sign_in", mapOf("phone" to phone, "phone_code_hash" to phoneCodeHash, "code" to code)))

    fun checkPassword(password: String): JsonObject =
        asObject(call("check_password", "password" to password))

    /** Starts a QR login. Show the returned "url" as a QR code, then poll [qrCheck]. */
    fun qrLogin(): JsonObject = asObject(call("qr_login"))

    /** Status "pending" until the code is scanned, then "ok" or "password_required". */
    fun qrCheck(): JsonObject = asObject(call("qr_check"))

    /** Milliseconds between [qrCheck] polls inside [start]. */
    @Volatile var qrPollMs: Long = 1000

    /**
     * Connects and logs in if the session is not authorized, prompting on the terminal for
     * anything not given. A code of "r" asks Telegram to resend it. Pass [qr] to log in with a
     * QR code instead of a phone number; it receives the login URL to display.
     */
    @JvmOverloads
    fun start(
        botToken: String? = null,
        phone: (() -> String)? = null,
        code: (() -> String)? = null,
        password: (() -> String)? = null,
        qr: ((String) -> Unit)? = null,
        attempts: Int = 5
    ): JsonObject {
        connect()
        if (isAuthorized()) return getMe()
        val token = botToken ?: this.botToken
        if (token != null) {
            botSignIn(token)
            return getMe()
        }
        val result = if (qr != null) loginQr(qr) else loginPhone(phone, code, attempts)
        if (result.str("status") == "password_required") {
            loginPassword(password, result.str("hint"), attempts)
        }
        return getMe()
    }

    private fun loginPhone(phone: (() -> String)?, code: (() -> String)?, attempts: Int): JsonObject {
        var result = requestLoginCode(phone?.invoke() ?: prompt("phone: "))
        var wrong = 0
        while (result.str("status") == "code_required") {
            val entered = (code?.invoke() ?: prompt("code (r = resend): ")).trim()
            if (entered.equals("r", ignoreCase = true)) {
                result = resendCode()
                continue
            }
            try {
                result = signIn(entered)
            } catch (e: AuthException) {
                if (++wrong >= attempts) throw e
                System.err.println("wrong code, try again")
            }
        }
        return result
    }

    private fun loginQr(show: (String) -> Unit): JsonObject {
        var shown: String? = null
        while (true) {
            val url = qrLogin().str("url") ?: throw FerogramException(-100, 0, "no QR url in reply")
            if (url != shown) {
                shown = url
                show(url)
            }
            for (i in 1..5) {
                Thread.sleep(qrPollMs)
                val r = qrCheck()
                if (r.str("status") != "pending") return r
            }
        }
    }

    private fun loginPassword(password: (() -> String)?, hint: String?, attempts: Int) {
        val label = "2FA password" + (if (hint != null) " (hint: $hint)" else "") + ": "
        var wrong = 0
        while (true) {
            val pw = password?.invoke() ?: promptSecret(label)
            try {
                checkPassword(pw)
                return
            } catch (e: AuthException) {
                if (++wrong >= attempts) throw e
                System.err.println("wrong password, try again")
            }
        }
    }

    private fun prompt(label: String): String {
        print(label)
        return readLine() ?: ""
    }

    private fun promptSecret(label: String): String {
        val console = System.console() ?: return prompt(label)
        return String(console.readPassword(label))
    }

    fun getMe(): JsonObject = asObject(call("get_me"))

    fun exportSessionString(): String = asObject(call("export_session_string")).str("session") ?: ""

    fun saveSession() {
        call("save_session")
    }

    fun signOut(): Boolean = asObject(call("sign_out")).bool("signed_out") == true

    // messages

    @JvmOverloads
    fun sendMessage(
        peer: Any,
        text: String,
        replyTo: Int? = null,
        silent: Boolean? = null,
        noWebpage: Boolean? = null,
        noforwards: Boolean? = null,
        parseMode: String? = null,
        buttons: List<List<Button>>? = null
    ): Message = Message(this, asObject(call("send_message", mapOf(
        "peer" to peer, "text" to text, "reply_to" to replyTo, "silent" to silent,
        "no_webpage" to noWebpage, "noforwards" to noforwards, "parse_mode" to parseMode,
        "buttons" to buttons?.map { row -> row.map { it.toMap() } }
    ))))

    @JvmOverloads
    fun sendFile(
        peer: Any,
        path: String,
        caption: String? = null,
        asPhoto: Boolean? = null,
        replyTo: Int? = null,
        silent: Boolean? = null,
        parseMode: String? = null
    ): Message = Message(this, asObject(call("send_file", mapOf(
        "peer" to peer, "path" to path, "caption" to caption, "as_photo" to asPhoto,
        "reply_to" to replyTo, "silent" to silent, "parse_mode" to parseMode
    ))))

    @JvmOverloads
    fun editMessage(
        peer: Any,
        messageId: Int,
        text: String,
        parseMode: String? = null,
        noWebpage: Boolean? = null,
        buttons: List<List<Button>>? = null
    ): JsonObject = asObject(call("edit_message", mapOf(
        "peer" to peer, "message_id" to messageId, "text" to text, "parse_mode" to parseMode,
        "no_webpage" to noWebpage, "buttons" to buttons?.map { row -> row.map { it.toMap() } }
    )))

    @JvmOverloads
    fun deleteMessages(ids: List<Int>, peer: Any? = null, revoke: Boolean = true): JsonObject =
        asObject(call("delete_messages", mapOf("ids" to ids, "peer" to peer, "revoke" to revoke)))

    @JvmOverloads
    fun forwardMessages(
        to: Any,
        from: Any,
        ids: List<Int>,
        silent: Boolean? = null,
        dropAuthor: Boolean? = null,
        noforwards: Boolean? = null
    ): List<Message> = messages(call("forward_messages", mapOf(
        "to" to to, "from" to from, "ids" to ids, "silent" to silent,
        "drop_author" to dropAuthor, "noforwards" to noforwards
    )))

    @JvmOverloads
    fun getHistory(peer: Any, limit: Int = 20, offsetId: Int = 0, addOffset: Int = 0): List<Message> =
        messages(call("get_history", mapOf(
            "peer" to peer, "limit" to limit, "offset_id" to offsetId, "add_offset" to addOffset
        )))

    fun getMessages(peer: Any, ids: List<Int>): List<Message> =
        messages(call("get_messages", mapOf("peer" to peer, "ids" to ids)))

    @JvmOverloads
    fun answerCallback(queryId: Long, text: String? = null, alert: Boolean = false): Boolean =
        asObject(call("answer_callback", mapOf(
            "query_id" to queryId, "text" to text, "alert" to alert
        ))).bool("answered") == true

    fun resolvePeer(peer: Any): JsonObject = asObject(call("resolve_peer", mapOf("peer" to peer)))

    private fun messages(reply: Any?): List<Message> =
        asObject(reply).list("messages").orEmpty().map { Message(this, asObject(it)) }

    // updates

    /** The next update, or null if none arrived within [timeoutMs]. */
    @JvmOverloads
    fun nextUpdate(timeoutMs: Long = 5000): Update? {
        val out = FgBuf()
        try {
            val rc = ok(lib.fg_next_update(h(), timeoutMs, out))
            if (rc == FG_TIMEOUT) return null
            return wrapUpdate(this, asObject(Json.parse(out.text())))
        } finally {
            lib.fg_buf_free(out)
        }
    }

    @JvmSynthetic
    fun onMessage(
        command: String? = null,
        pattern: String? = null,
        isPrivate: Boolean? = null,
        outgoing: Boolean = false,
        edited: Boolean = false,
        handler: (Message) -> Unit
    ) {
        val re = pattern?.let { Regex(it) }
        val cmd = command?.let { Regex("^/" + Regex.escape(it) + "(@\\w+)?(\\s|$)") }
        val types = if (edited) setOf("new_message", "message_edited") else setOf("new_message")
        register(types, { u ->
            val m = u as Message
            (outgoing || !m.outgoing) &&
                (isPrivate == null || (m.chatType == "private") == isPrivate) &&
                (cmd == null || cmd.containsMatchIn(m.text)) &&
                (re == null || re.containsMatchIn(m.text))
        }, { handler(it as Message) })
    }

    @JvmSynthetic
    fun onCallbackQuery(data: String? = null, handler: (CallbackQuery) -> Unit) {
        register(setOf("callback_query"), { u -> data == null || (u as CallbackQuery).data == data },
            { handler(it as CallbackQuery) })
    }

    @JvmSynthetic
    fun onUpdate(vararg types: String, handler: (Update) -> Unit) {
        register(types.toSet(), { true }, handler)
    }

    // Overloads for Java, where a lambda must not be ambiguous with a Kotlin function type.

    fun onMessage(handler: Consumer<Message>) = onMessage { handler.accept(it) }

    fun onMessage(command: String, handler: Consumer<Message>) =
        onMessage(command = command) { handler.accept(it) }

    fun onMessage(
        command: String?,
        pattern: String?,
        isPrivate: Boolean?,
        outgoing: Boolean,
        edited: Boolean,
        handler: Consumer<Message>
    ) = onMessage(command, pattern, isPrivate, outgoing, edited) { handler.accept(it) }

    fun onCallbackQuery(handler: Consumer<CallbackQuery>) = onCallbackQuery { handler.accept(it) }

    fun onCallbackQuery(data: String, handler: Consumer<CallbackQuery>) =
        onCallbackQuery(data) { handler.accept(it) }

    fun onUpdate(type: String, handler: Consumer<Update>) = onUpdate(type) { handler.accept(it) }

    private fun register(types: Set<String>, match: (Update) -> Boolean, fn: (Update) -> Unit) {
        handlers.add(Handler(types, match, fn))
    }

    /** Runs the matching handlers. Exceptions in a handler are printed and swallowed. */
    fun dispatch(update: Update) {
        for (h in handlers) {
            if (update.type in h.types && h.match(update)) {
                try {
                    h.fn(update)
                } catch (e: Exception) {
                    e.printStackTrace()
                }
            }
        }
    }

    /** Logs in if needed, then dispatches updates until the client is closed. */
    @JvmOverloads
    fun run(pollMs: Long = 1000) {
        start()
        try {
            while (true) {
                val update = try {
                    nextUpdate(pollMs)
                } catch (e: ClosedException) {
                    break
                } catch (e: IllegalStateException) {
                    break
                }
                if (update != null) dispatch(update)
            }
        } finally {
            close()
        }
    }

    @JvmOverloads
    fun runInBackground(pollMs: Long = 1000): Thread =
        Thread { run(pollMs) }.also { it.isDaemon = false; it.start() }
}
