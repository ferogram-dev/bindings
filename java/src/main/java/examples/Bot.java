package examples;

import ferogram.Button;
import ferogram.Client;

import java.util.Arrays;

public class Bot {
    public static void main(String[] args) {
        Client bot = new Client(
                Integer.parseInt(System.getenv("FG_API_ID")),
                System.getenv("FG_API_HASH"),
                "bot.session",
                null,
                System.getenv("FG_BOT_TOKEN"));

        bot.onMessage("start", msg -> msg.reply("Pick one:", null, null,
                Arrays.asList(Arrays.asList(Button.callback("Yes", "yes"), Button.callback("No", "no")))));

        bot.onCallbackQuery(q -> {
            q.answer("You picked " + q.getData());
            q.edit("You picked: " + q.getData());
        });

        bot.run();
    }
}
