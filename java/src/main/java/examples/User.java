package examples;

import ferogram.Client;
import ferogram.Message;

public class User {
    public static void main(String[] args) {
        try (Client app = new Client(
                Integer.parseInt(System.getenv("FG_API_ID")), System.getenv("FG_API_HASH"), "me.session")) {
            app.start();
            app.sendMessage("me", "hello from ferogram");
            for (Message m : app.getHistory("me", 3)) {
                System.out.println(m.getId() + " " + m.getText());
            }
            // Every Telegram function, by namespace:
            System.out.println(app.getApi().getMessages().getHistory("me", 1, 0, 0, 0, 0, 0, 0L));
        }
    }
}
