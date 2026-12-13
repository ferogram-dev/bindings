import ferogram.Button
import ferogram.Client

fun main() {
    val bot = Client(
        System.getenv("FG_API_ID").toInt(),
        System.getenv("FG_API_HASH"),
        botToken = System.getenv("FG_BOT_TOKEN"),
        session = "bot.session"
    )

    bot.onMessage(command = "start") { msg ->
        msg.reply("Pick one:", buttons = listOf(listOf(Button("Yes", data = "yes"), Button("No", data = "no"))))
    }

    bot.onCallbackQuery { q ->
        q.answer("You picked ${q.data}")
        q.edit("You picked: ${q.data}")
    }

    bot.onMessage(isPrivate = true) { msg ->
        if (!msg.text.startsWith("/")) msg.reply(msg.text)
    }

    bot.run()
}
