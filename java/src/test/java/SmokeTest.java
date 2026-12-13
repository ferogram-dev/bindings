import ferogram.Button;
import ferogram.CallbackQuery;
import ferogram.Client;
import ferogram.JsonObjects;
import ferogram.Json;
import ferogram.Message;
import ferogram.NotConnectedException;
import ferogram.RpcException;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** Offline checks of the Java-facing API. Run against a real native library. */
public class SmokeTest {
    static int passed = 0;
    static int failed = 0;

    static void check(boolean ok, String what) {
        if (ok) {
            passed++;
        } else {
            failed++;
            System.out.println("FAIL " + what);
        }
    }

    /** Records calls instead of talking to Telegram. */
    static class Fake extends Client {
        final List<String> methods = new ArrayList<>();
        final List<Map<String, ?>> args = new ArrayList<>();

        Fake() {
            super(1, "hash");
        }

        @Override
        public Object call(String method, Map<String, ?> a) {
            methods.add(method);
            args.add(a);
            Map<String, Object> reply = new HashMap<>();
            reply.put("type", "message");
            reply.put("id", 9L);
            reply.put("chat_id", 77L);
            reply.put("text", "x");
            return reply;
        }
    }

    static String message(String text) {
        return "{\"type\":\"new_message\",\"id\":5,\"chat_id\":77,\"chat_type\":\"private\","
                + "\"text\":\"" + text + "\",\"outgoing\":false}";
    }

    @SuppressWarnings("unchecked")
    public static void main(String[] argv) {
        try (Client c = new Client(1, "hash")) {
            Map<String, Object> info = (Map<String, Object>) c.call("tl_info", Collections.emptyMap());
            check(((Number) info.get("functions")).intValue() > 800, "tl_info over JNA");
            try {
                c.call("get_me", Collections.emptyMap());
                check(false, "get_me should throw");
            } catch (NotConnectedException e) {
                check(e.getCode() == -6, "NotConnectedException code");
            }
            check(c.encode("users.getUsers", Collections.singletonMap("id", Arrays.asList("inputUserSelf"))).length == 16,
                    "encode");
            check(!c.getNativeVersion().isEmpty(), "native version");
        }

        Fake f = new Fake();
        Message sent = f.sendMessage("me", "hi");
        check(sent.getId() == 9 && f.methods.get(0).equals("send_message"), "sendMessage(peer, text) overload");
        check(f.args.get(0).get("text").equals("hi"), "sendMessage arguments");

        f.sendMessage("me", "hi", 5, true);
        check(Integer.valueOf(5).equals(f.args.get(1).get("reply_to")) && Boolean.TRUE.equals(f.args.get(1).get("silent")),
                "sendMessage with options");

        f.sendMessage("me", "pick", null, null, null, null, null,
                Arrays.asList(Arrays.asList(Button.callback("Yes", "y"), Button.url("Docs", "https://x"))));
        List<?> rows = (List<?>) f.args.get(2).get("buttons");
        check(rows.size() == 1 && ((List<?>) rows.get(0)).size() == 2, "buttons reach the call");

        f.getApi().getMessages().getHistory("@x", 3, 0, 0, 0, 0, 0, 0L);
        check(f.methods.get(f.methods.size() - 1).equals("messages.getHistory"), "getApi().getMessages()");
        check(Integer.valueOf(3).equals(f.args.get(f.args.size() - 1).get("limit")), "generated call arguments");

        List<String> hits = new ArrayList<>();
        f.onMessage("start", m -> hits.add("start:" + m.getText()));
        f.onMessage(m -> hits.add("any:" + m.getText()));
        f.onCallbackQuery("y", q -> hits.add("cb:" + q.getData()));
        f.dispatch(f.updateFromJson(message("/start")));
        f.dispatch(f.updateFromJson(message("hello")));
        f.dispatch(f.updateFromJson(
                "{\"type\":\"callback_query\",\"query_id\":1,\"data\":{\"base64\":\"eQ==\",\"text\":\"y\"}}"));
        f.dispatch(f.updateFromJson(
                "{\"type\":\"callback_query\",\"query_id\":2,\"data\":{\"base64\":\"bg==\",\"text\":\"n\"}}"));
        check(hits.equals(Arrays.asList("start:/start", "any:/start", "any:hello", "cb:y")), "Consumer handlers " + hits);

        Message m = (Message) f.updateFromJson(message("quoted"));
        f.methods.clear();
        f.args.clear();
        m.reply("pong");
        check(Integer.valueOf(5).equals(f.args.get(0).get("reply_to")), "Message.reply overload quotes the message");

        Object parsed = Json.parse("{\"a\":[1,2.5,\"x\"],\"b\":{\"c\":true}}");
        check(Json.stringify(parsed).equals("{\"a\":[1,2.5,\"x\"],\"b\":{\"c\":true}}"), "Json round trip");
        Map<String, Object> obj = (Map<String, Object>) parsed;
        check(JsonObjects.obj(obj, "b") != null && Boolean.TRUE.equals(JsonObjects.bool(JsonObjects.obj(obj, "b"), "c")),
                "JsonObjects helpers");

        Map<String, Object> nums = (Map<String, Object>) Json.parse("{\"n\":7,\"s\":\"8\"}");
        check(JsonObjects.longOf(nums, "n") == 7L && JsonObjects.intOf(nums, "s") == 8, "longOf and intOf");

        check(new RpcException(-3, 420, "RPC 420: FLOOD_WAIT (value: 30)").getFloodWait() == 30, "floodWait");

        System.out.println("java: passed " + passed + ", failed " + failed);
        if (failed > 0) {
            System.exit(1);
        }
    }
}
