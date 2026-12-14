package ferogram

import kotlin.system.exitProcess

class FakeClient(
    private val replies: Map<String, Any?> = emptyMap(),
    private val handler: ((String, Map<String, Any?>) -> Any?)? = null
) : Client(1, "hash") {
    val calls = ArrayList<Pair<String, Map<String, Any?>>>()

    override fun connect() {}

    override fun call(method: String, args: Map<String, Any?>): Any? {
        val sent = args.filterValues { it != null }
        calls.add(method to sent)
        if (handler != null) return handler.invoke(method, sent)
        return replies[method] ?: mapOf(
            "type" to "message", "id" to 9L, "chat_id" to 77L, "outgoing" to true, "text" to "x"
        )
    }
}

private fun answers(vararg values: String): () -> String {
    var i = 0
    return { values[i++] }
}

private var failures = 0
private var passed = 0

private fun test(name: String, body: () -> Unit) {
    try {
        body()
        passed++
    } catch (e: Throwable) {
        failures++
        println("FAIL $name: $e")
        e.printStackTrace()
    }
}

private fun eq(expected: Any?, actual: Any?) {
    if (expected != actual) throw AssertionError("expected <$expected> but was <$actual>")
}

private inline fun <reified T : Throwable> raises(body: () -> Unit) {
    try {
        body()
    } catch (e: Throwable) {
        if (e is T) return
        throw AssertionError("expected ${T::class.java.simpleName} but got $e")
    }
    throw AssertionError("expected ${T::class.java.simpleName} but nothing was thrown")
}

private fun incoming(text: String = "/start now", type: String = "new_message", id: Long = 5,
                     chatType: String = "private", outgoing: Boolean = false): JsonObject = mapOf(
    "type" to type, "id" to id, "chat_id" to 77L, "chat_type" to chatType, "sender_id" to 77L,
    "text" to text, "date" to 1L, "outgoing" to outgoing
)

fun main(args: Array<String>) {
    test("json round trip") {
        val src = "{\"a\":[1,2.5,\"x\\n\\u00e9\",true,null],\"b\":{\"c\":-3},\"big\":9007199254740993}"
        val v = Json.parse(src) as Map<*, *>
        eq(listOf(1L, 2.5, "x\né", true, null), v["a"])
        eq(-3L, (v["b"] as Map<*, *>)["c"])
        eq(9007199254740993L, v["big"])
        eq(v, Json.parse(Json.stringify(v)))
    }

    test("json escapes and unicode") {
        eq("\"a\\\"b\\\\c\\n\\u0001\"", Json.stringify("a\"b\\c\n\u0001"))
        eq("\uD83D\uDE00", Json.parse("\"\\ud83d\\ude00\""))
        eq("{\"k\":[1,\"x\",null,true]}", Json.stringify(mapOf("k" to listOf(1, "x", null, true))))
        eq("\"AQID\"", Json.stringify(byteArrayOf(1, 2, 3)))
    }

    test("json errors") {
        raises<IllegalArgumentException> { Json.parse("{\"a\":") }
        raises<IllegalArgumentException> { Json.parse("[1,2] x") }
        raises<IllegalArgumentException> { Json.parse("{1:2}") }
    }

    test("object helpers") {
        val o = Json.parse("{\"n\":5,\"s\":\"7\",\"t\":\"x\",\"o\":{\"k\":true},\"l\":[1]}") as JsonObject
        eq(5, o.int("n"))
        eq(7L, o.long("s"))
        eq("x", o.str("t"))
        eq(true, o.obj("o")?.bool("k"))
        eq(1, o.list("l")?.size)
        eq(null, o.str("missing"))
    }

    test("native library answers offline") {
        val c = Client(1, "hash")
        val info = asObject(c.call("tl_info"))
        check((info.long("functions") ?: 0) > 800)
        eq(LAYER.toLong(), info.long("layer"))
        raises<NotConnectedException> { c.call("get_me") }
        eq(16, c.encode("users.getUsers", mapOf("id" to listOf("inputUserSelf"))).size)
        eq(true, c.decode("account.checkUsername", byteArrayOf(0xb5.toByte(), 0x75, 0x72, 0x99.toByte())))
        c.close()
    }

    test("abi version check") {
        checkAbi(1)
        raises<IllegalStateException> { checkAbi(2) }
        eq(1, NativeLib.load(null).fg_abi_version())
    }

    test("bad config") {
        raises<FerogramException> { Client(0, "hash") }
    }

    test("generated api maps arguments") {
        val f = FakeClient()
        f.messages.getHistory("@telegram", 3)
        val (method, args) = f.calls[0]
        eq("messages.getHistory", method)
        eq("@telegram", args["peer"])
        eq(3, args["limit"])
        eq(0, args["offset_id"])
        eq(0L, args["hash"])
    }

    test("generated api optional parameters") {
        val f = FakeClient()
        f.messages.sendMessage("@x", "hi", silent = true)
        eq(mapOf("peer" to "@x", "message" to "hi", "silent" to true), f.calls[0].second)
    }

    test("generated api return types") {
        val f = FakeClient(mapOf(
            "users.getUsers" to listOf(mapOf("first_name" to "X")),
            "account.checkUsername" to true
        ))
        eq("X", (f.users.getUsers(listOf("@durov"))[0] as Map<*, *>)["first_name"])
        eq(true, f.account.checkUsername("name"))
        check(LAYER > 200)
    }

    test("friendly send_message packs buttons") {
        val f = FakeClient()
        val m = f.sendMessage("me", "hi", silent = true,
            buttons = listOf(listOf(Button("Yes", data = "y"), Button("Docs", url = "https://x"))))
        check(m is Message)
        val args = f.calls[0].second
        eq("send_message", f.calls[0].first)
        eq(true, args["silent"])
        eq(listOf(listOf(mapOf("text" to "Yes", "data" to "y"), mapOf("text" to "Docs", "url" to "https://x"))),
            args["buttons"])
    }

    test("reply quotes and respond does not") {
        val f = FakeClient()
        val m = Message(f, incoming())
        m.reply("a")
        m.respond("b")
        eq(5, f.calls[0].second["reply_to"])
        eq(77L, f.calls[0].second["peer"])
        check("reply_to" !in f.calls[1].second)
    }

    test("edit delete forward") {
        val f = FakeClient(mapOf("forward_messages" to mapOf("messages" to listOf(mapOf("type" to "message", "id" to 1L)))))
        val m = Message(f, incoming())
        m.edit("new")
        m.delete()
        val out = m.forwardTo("@other")
        eq(mapOf("peer" to 77L, "message_id" to 5, "text" to "new"), f.calls[0].second)
        eq(mapOf("ids" to listOf(5), "peer" to 77L, "revoke" to true), f.calls[1].second)
        eq(77L, f.calls[2].second["from"])
        check(out[0] is Message)
    }

    test("callback query") {
        val f = FakeClient(mapOf("answer_callback" to mapOf("answered" to true)))
        val q = wrapUpdate(f, mapOf("type" to "callback_query", "query_id" to 3L, "chat_id" to 77L,
            "message_id" to 8L, "data" to mapOf("base64" to "eQ==", "text" to "y")))
        check(q is CallbackQuery)
        q as CallbackQuery
        eq("y", q.data)
        eq(true, q.answer("ok"))
        q.edit("done")
        eq(mapOf("query_id" to 3L, "text" to "ok", "alert" to false), f.calls[0].second)
        eq(8, f.calls[1].second["message_id"])
    }

    test("history parses messages") {
        val f = FakeClient(mapOf("get_history" to mapOf("messages" to listOf(incoming(), incoming(id = 6)))))
        val list = f.getHistory("me", 2)
        eq(listOf(5, 6), list.map { it.id })
        eq("/start now", list[0].text)
    }

    test("unknown updates stay generic") {
        val u = wrapUpdate(FakeClient(), mapOf("type" to "raw", "name" to "updateX"))
        eq("raw", u.type)
        eq("updateX", u["name"])
    }

    test("command filter") {
        val f = FakeClient()
        val hits = ArrayList<Int>()
        f.onMessage(command = "start") { hits.add(it.id) }
        f.dispatch(wrapUpdate(f, incoming()))
        f.dispatch(wrapUpdate(f, incoming(text = "/startx", id = 6)))
        f.dispatch(wrapUpdate(f, incoming(text = "/start@bot", id = 7)))
        eq(listOf(5, 7), hits)
    }

    test("pattern private and outgoing filters") {
        val f = FakeClient()
        val hits = ArrayList<Int>()
        f.onMessage(pattern = "^hel+o", isPrivate = true) { hits.add(it.id) }
        f.dispatch(wrapUpdate(f, incoming(text = "hello", id = 1)))
        f.dispatch(wrapUpdate(f, incoming(text = "hello", id = 2, chatType = "group")))
        f.dispatch(wrapUpdate(f, incoming(text = "hello", id = 3, outgoing = true)))
        eq(listOf(1), hits)
    }

    test("callback and generic handlers") {
        val f = FakeClient()
        val seen = ArrayList<String>()
        f.onCallbackQuery(data = "y") { seen.add("yes:" + it.data) }
        f.onCallbackQuery { seen.add("any:" + it.data) }
        f.onUpdate("raw") { seen.add("raw:" + it["name"]) }
        fun cb(d: String) = wrapUpdate(f, mapOf("type" to "callback_query", "data" to mapOf("text" to d)))
        f.dispatch(cb("y"))
        f.dispatch(cb("n"))
        f.dispatch(wrapUpdate(f, mapOf("type" to "raw", "name" to "u")))
        eq(listOf("yes:y", "any:y", "any:n", "raw:u"), seen)
    }

    test("handler errors do not stop dispatch") {
        val f = FakeClient()
        val hits = ArrayList<Int>()
        f.onMessage { throw IllegalStateException("boom") }
        f.onMessage { hits.add(it.id) }
        val err = System.err
        System.setErr(java.io.PrintStream(java.io.ByteArrayOutputStream()))
        try {
            f.dispatch(wrapUpdate(f, incoming()))
        } finally {
            System.setErr(err)
        }
        eq(listOf(5), hits)
    }

    test("flood wait") {
        eq(30, RpcException(-3, 420, "RPC 420: FLOOD_WAIT (value: 30)").floodWait)
        eq(null, RpcException(-3, 400, "RPC 400: PEER_ID_INVALID").floodWait)
    }

    test("login helpers send the right arguments") {
        val f = FakeClient(handler = { m, _ ->
            when (m) {
                "qr_login" -> mapOf("url" to "tg://login?token=a", "expires" to 1L)
                else -> mapOf("status" to "code_required")
            }
        })
        f.resendCode("sms")
        f.signInWith("+1", "h", "123")
        f.requestLoginCode("+1")
        f.signIn("9")
        f.checkPassword("pw")
        eq("tg://login?token=a", f.qrLogin().str("url"))
        eq(mapOf("reason" to "sms"), f.calls[0].second)
        eq(mapOf("phone" to "+1", "phone_code_hash" to "h", "code" to "123"), f.calls[1].second)
        eq(mapOf("phone" to "+1"), f.calls[2].second)
        eq(mapOf("code" to "9"), f.calls[3].second)
        eq(mapOf("password" to "pw"), f.calls[4].second)
        eq("qr_login", f.calls[5].first)
    }

    test("start logs a bot in") {
        val f = FakeClient(handler = { m, _ ->
            when (m) {
                "is_authorized" -> mapOf("authorized" to false)
                "bot_sign_in" -> mapOf("status" to "ok")
                "get_me" -> mapOf("id" to 5L, "bot" to true)
                else -> throw IllegalStateException(m)
            }
        })
        val me = f.start(botToken = "1:x")
        eq(true, me.bool("bot"))
        eq(listOf("is_authorized", "bot_sign_in", "get_me"), f.calls.map { it.first })
    }

    test("start skips login when authorized") {
        val f = FakeClient(handler = { m, _ ->
            if (m == "is_authorized") mapOf("authorized" to true) else mapOf("id" to 1L)
        })
        f.start(botToken = "ignored")
        eq(listOf("is_authorized", "get_me"), f.calls.map { it.first })
    }

    test("start logs a user in with resend, wrong code and password") {
        var signIns = 0
        val f = FakeClient(handler = { m, a ->
            when (m) {
                "is_authorized" -> mapOf("authorized" to false)
                "request_login_code", "resend_code" ->
                    mapOf("status" to "code_required", "phone" to "+1", "phone_code_hash" to "h")
                "sign_in" -> {
                    signIns++
                    if (signIns == 1) throw AuthException(-9, 0, "wrong")
                    mapOf("status" to "password_required", "hint" to "pet")
                }
                "check_password" ->
                    if (a["password"] == "good") mapOf("status" to "ok") else throw AuthException(-9, 0, "wrong")
                "get_me" -> mapOf("id" to 9L, "first_name" to "A")
                else -> throw IllegalStateException(m)
            }
        })
        val me = f.start(phone = { "+1555" }, code = answers("r", "111", "222"), password = answers("bad", "good"))
        eq(9L, me.long("id"))
        eq(listOf("is_authorized", "request_login_code", "resend_code", "sign_in", "sign_in",
            "check_password", "check_password", "get_me"), f.calls.map { it.first })
    }

    test("start gives up after the allowed attempts") {
        val f = FakeClient(handler = { m, _ ->
            when (m) {
                "is_authorized" -> mapOf("authorized" to false)
                "request_login_code" -> mapOf("status" to "code_required")
                else -> throw AuthException(-9, 0, "wrong")
            }
        })
        raises<AuthException> { f.start(phone = { "+1" }, code = answers("1", "2", "3", "4"), attempts = 3) }
        eq(3, f.calls.count { it.first == "sign_in" })
    }

    test("start logs in with a QR code") {
        var checks = 0
        val f = FakeClient(handler = { m, _ ->
            when (m) {
                "is_authorized" -> mapOf("authorized" to false)
                "qr_login" -> mapOf("url" to "tg://login?token=t")
                "qr_check" -> if (++checks < 3) mapOf("status" to "pending") else mapOf("status" to "ok")
                else -> mapOf("id" to 2L)
            }
        })
        f.qrPollMs = 1
        val shown = ArrayList<String>()
        f.start(qr = { shown.add(it) })
        eq(listOf("tg://login?token=t"), shown)
        eq(3, checks)
    }

    test("updateFromJson parses and dispatches") {
        val f = FakeClient()
        val hits = ArrayList<String>()
        f.onMessage { hits.add(it.text) }
        f.dispatch(f.updateFromJson("{\"type\":\"new_message\",\"id\":1,\"chat_id\":2,\"text\":\"hey\",\"outgoing\":false}"))
        eq(listOf("hey"), hits)
    }

    test("api object exposes every namespace") {
        val f = FakeClient()
        f.api.messages.getHistory("@x", 1)
        eq("messages.getHistory", f.calls[0].first)
        check(f.api.users is UsersApi)
    }

    test("button factories") {
        eq(mapOf("text" to "a", "data" to "d"), Button.callback("a", "d").toMap())
        eq(mapOf("text" to "b", "url" to "https://x"), Button.url("b", "https://x").toMap())
        eq(mapOf("text" to "c", "web_app" to "https://w"), Button.webApp("c", "https://w").toMap())
        eq(mapOf("text" to "d", "copy_text" to "t"), Button.copyText("d", "t").toMap())
    }

    println("passed $passed, failed $failures")
    if (failures > 0) exitProcess(1)
}
