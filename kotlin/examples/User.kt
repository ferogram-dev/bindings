import ferogram.Client
import ferogram.messages
import ferogram.str

fun main() {
    Client(System.getenv("FG_API_ID").toInt(), System.getenv("FG_API_HASH"), session = "me.session").use { app ->
        val me = app.start()
        println("signed in as ${me.str("first_name")}")
        app.sendMessage("me", "hello from ferogram")
        for (m in app.getHistory("me", limit = 3)) println("${m.id} ${m.text}")
        println(app.messages.getHistory("me", 1))
    }
}
