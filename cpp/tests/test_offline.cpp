// Offline tests of the C++ binding. Link against a real libferogram_ffi.
#include <cstdlib>
#include <iostream>
#include <sstream>

#include "ferogram/api.hpp"

using namespace ferogram;

static int g_checks = 0, g_failed = 0;
static const char* g_test = "";

#define CHECK(cond)                                                              \
  do {                                                                           \
    ++g_checks;                                                                  \
    if (!(cond)) {                                                               \
      ++g_failed;                                                                \
      std::cout << "FAIL [" << g_test << "] line " << __LINE__ << ": " #cond "\n"; \
    }                                                                            \
  } while (0)

#define CHECK_THROWS(expr, Type)                                                 \
  do {                                                                           \
    ++g_checks;                                                                  \
    bool ok = false;                                                             \
    try {                                                                        \
      (void)(expr);                                                              \
    } catch (const Type&) {                                                      \
      ok = true;                                                                 \
    } catch (...) {                                                              \
    }                                                                            \
    if (!ok) {                                                                   \
      ++g_failed;                                                                \
      std::cout << "FAIL [" << g_test << "] line " << __LINE__ << ": expected " #Type "\n"; \
    }                                                                            \
  } while (0)

#define TEST(name) static void name(); static struct name##_reg { name##_reg() { tests().push_back({#name, name}); } } name##_instance; static void name()

struct Case { const char* name; void (*fn)(); };
static std::vector<Case>& tests() { static std::vector<Case> t; return t; }

static ClientOptions opts() {
  ClientOptions o;
  o.api_id = 1;
  o.api_hash = "hash";
  return o;
}

/// A client whose calls go to a handler instead of Telegram.
class Fake : public Client {
 public:
  using Handler = std::function<Json(const std::string&, const Json&)>;
  explicit Fake(Handler h = [](const std::string&, const Json&) { return Json::object(); })
      : Client(opts()), handler_(std::move(h)) {}

  std::vector<std::pair<std::string, Json>> calls;
  std::vector<Update> queued;

  void connect() override {}
  Json call(std::string_view method, const Json& args = Json::object()) override {
    calls.emplace_back(std::string(method), args);
    return handler_(std::string(method), args);
  }
  std::optional<Update> next_update(int) override {
    if (queued.empty()) throw ClosedError(FG_ERR_CLOSED, "closed");
    Update u = queued.front();
    queued.erase(queued.begin());
    return u;
  }
  std::vector<std::string> methods() const {
    std::vector<std::string> out;
    for (const auto& c : calls) out.push_back(c.first);
    return out;
  }

 private:
  Handler handler_;
};

static std::string incoming(const std::string& text = "/start now", const std::string& type = "new_message",
                            int id = 5, const std::string& chat_type = "private", bool outgoing = false) {
  return Json::object({{"type", type}, {"id", id}, {"chat_id", 77}, {"chat_type", chat_type},
                       {"sender_id", 77}, {"text", text}, {"date", 1}, {"outgoing", outgoing}}).dump();
}

static std::function<std::string()> answers(std::vector<std::string> v) {
  auto i = std::make_shared<size_t>(0);
  return [v, i]() { return v.at((*i)++); };
}

// json

TEST(json_parse_and_dump) {
  Json v = Json::parse(R"({"a":[1,2.5,"x\n\u00e9",true,null],"b":{"c":-3},"big":9007199254740993,"e":"\ud83d\ude00"})");
  CHECK(v["a"][0].integer() == 1 && v["a"][1].number() == 2.5);
  CHECK(v["a"][2].str() == "x\n\xc3\xa9");
  CHECK(v["b"]["c"].integer() == -3);
  CHECK(v["big"].integer() == 9007199254740993LL);
  CHECK(v["e"].str() == "\xf0\x9f\x98\x80");
  CHECK(Json::parse(v.dump()) == v);
  CHECK(Json::parse(R"({"s":"123"})")["s"].integer() == 123);
}

TEST(json_reading_never_modifies) {
  const Json v = Json::parse(R"({"a":[1]})");
  CHECK(v["missing"]["deeper"][3].is_null());
  CHECK(!v.contains("missing"));
  CHECK(v["a"][99].is_null());
  CHECK(v["a"].size() == 1);
}

TEST(json_building_and_escaping) {
  Json o = Json::object({{"k", Json::array({1, "x", nullptr, true})}});
  o.set("q", "a\"b\\c\n\x01");
  CHECK(o.dump() == "{\"k\":[1,\"x\",null,true],\"q\":\"a\\\"b\\\\c\\n\\u0001\"}");
  Json copy = o;
  copy.set("k", 5);
  CHECK(o["k"].is_array() && copy["k"].is_int());
}

TEST(json_errors) {
  CHECK_THROWS(Json::parse("{\"a\":"), JsonError);
  CHECK_THROWS(Json::parse("[1] x"), JsonError);
  CHECK_THROWS(Json::parse("{1:2}"), JsonError);
  CHECK_THROWS(Json::parse(std::string(2000, '[')), JsonError);
  CHECK_THROWS(Json(5).elements(), JsonError);
}

TEST(base64_encoding) {
  CHECK(base64({1, 2, 3}) == "AQID");
  CHECK(base64({1, 2}) == "AQI=");
  CHECK(base64({1}) == "AQ==");
  CHECK(base64({}) == "");
}

// native library

TEST(native_library_answers_offline) {
  Client c(opts());
  Json info = c.call("tl_info");
  CHECK(info["functions"].integer() > 800 && info["layer"].integer() == api::kLayer);
  CHECK_THROWS(c.call("get_me"), NotConnectedError);
  CHECK(c.encode("users.getUsers", Json::object({{"id", Json::array({"inputUserSelf"})}})).size() == 16);
  CHECK(c.decode("account.checkUsername", {0xb5, 0x75, 0x72, 0x99}).boolean());
  CHECK(std::string(c.native_version()).find('.') != std::string::npos);
}

TEST(abi_version_is_checked) {
  detail::check_abi(1, 1);
  CHECK_THROWS(detail::check_abi(2, 1), Error);
  CHECK(fg_abi_version() == FG_ABI_VERSION);
}

TEST(bad_config_throws) {
  ClientOptions o;
  o.api_id = 0;
  o.api_hash = "x";
  CHECK_THROWS(Client{o}, Error);
}

TEST(errors_carry_codes) {
  Client c(opts());
  try {
    c.call("get_me");
    CHECK(false);
  } catch (const Error& e) {
    CHECK(e.code() == FG_ERR_NOT_CONNECTED);
  }
  Error flood(FG_ERR_RPC, "RPC 420: FLOOD_WAIT (value: 30)", 420);
  CHECK(flood.flood_wait() == 30 && flood.rpc_code() == 420);
  CHECK(!Error(FG_ERR_RPC, "RPC 400: PEER_ID_INVALID", 400).flood_wait());
}

TEST(calls_after_close_throw_closed) {
  Client c(opts());
  c.close();
  c.close();
  CHECK_THROWS(c.call("tl_info"), ClosedError);
}

TEST(failed_connect_reports_through_a_runtime_thread_callback) {
  ClientOptions o = opts();
  o.config.set("dc_addr", "127.0.0.1:1");
  Client c(o);
  std::future<Json> f = c.connect_async();
  bool threw = false;
  try {
    f.get();
  } catch (const Error& e) {
    threw = e.code() == FG_ERR_CONNECT;
  }
  CHECK(threw);
}

TEST(many_async_calls_all_complete) {
  Client c(opts());
  std::vector<std::future<Json>> all;
  for (int i = 0; i < 60; ++i) all.push_back(c.call_async("tl_info"));
  int ok = 0;
  for (auto& f : all) ok += f.get()["layer"].integer() == api::kLayer;
  CHECK(ok == 60);
  CHECK_THROWS(c.call_async("get_me").get(), NotConnectedError);
}

// friendly methods

TEST(send_message_packs_options_and_buttons) {
  Fake f([](const std::string&, const Json&) { return Json::parse(R"({"type":"message","id":9,"chat_id":77,"text":"x"})"); });
  SendOptions o;
  o.silent = true;
  o.reply_to = 4;
  o.buttons = {{Button::callback("Yes", "y"), Button::link("Docs", "https://x")}};
  Message m = f.send_message("me", "hi", o);
  CHECK(m.id() == 9);
  const Json& a = f.calls[0].second;
  CHECK(f.calls[0].first == "send_message" && a["peer"].str() == "me" && a["text"].str() == "hi");
  CHECK(a["silent"].boolean() && a["reply_to"].integer() == 4);
  CHECK(a["buttons"][0][0]["data"].str() == "y" && a["buttons"][0][1]["url"].str() == "https://x");
  CHECK(!a["buttons"][0][0].contains("url"));
  f.send_message(77, "n");
  CHECK(f.calls[1].second["peer"].integer() == 77 && !f.calls[1].second.contains("silent"));
}

TEST(reply_quotes_and_respond_does_not) {
  Fake f([](const std::string&, const Json&) { return Json::parse(R"({"type":"message","id":9,"chat_id":77})"); });
  Message m(&f, Json::parse(incoming()));
  m.reply("a");
  m.respond("b");
  CHECK(f.calls[0].second["reply_to"].integer() == 5 && f.calls[0].second["peer"].integer() == 77);
  CHECK(!f.calls[1].second.contains("reply_to"));
}

TEST(edit_delete_forward_history_files) {
  Json msg = Json::parse(R"({"type":"message","id":1,"chat_id":77,"text":"t"})");
  Fake f([&](const std::string& m, const Json&) {
    if (m == "send_file") return msg;
    return Json::object({{"messages", Json::array({msg, msg})}});
  });
  Message m(&f, Json::parse(incoming()));
  m.edit("new");
  m.remove();
  ForwardOptions fo;
  fo.drop_author = true;
  auto fwd = m.forward_to("@other", fo);
  CHECK(f.calls[0].second["message_id"].integer() == 5 && f.calls[0].second["text"].str() == "new");
  CHECK(f.calls[1].second["ids"][0].integer() == 5 && f.calls[1].second["peer"].integer() == 77 &&
        f.calls[1].second["revoke"].boolean());
  CHECK(f.calls[2].second["to"].str() == "@other" && f.calls[2].second["from"].integer() == 77 &&
        f.calls[2].second["drop_author"].boolean());
  CHECK(fwd.size() == 2);

  auto hist = f.get_history("@x", 5, 9);
  CHECK(hist.size() == 2 && f.calls[3].second["limit"].integer() == 5 && f.calls[3].second["offset_id"].integer() == 9);
  FileOptions file;
  file.caption = "hi";
  file.as_photo = true;
  file.silent = true;
  Message sent = f.send_file("@x", "/tmp/a.png", file);
  CHECK(sent.id() == 1);
  const Json& a = f.calls[4].second;
  CHECK(a["path"].str() == "/tmp/a.png" && a["caption"].str() == "hi" && a["as_photo"].boolean() && a["silent"].boolean());
  f.get_messages("@x", {1, 2});
  f.resolve_peer("@x");
  CHECK(f.calls[5].second["ids"][1].integer() == 2 && f.calls[6].first == "resolve_peer");
}

TEST(callback_queries) {
  Fake f([](const std::string& m, const Json&) {
    return m == "answer_callback" ? Json::object({{"answered", true}}) : Json::object();
  });
  Update u = f.update_from_json(R"({"type":"callback_query","query_id":3,"chat_id":77,"message_id":8,"data":{"base64":"eQ==","text":"y"}})");
  CallbackQuery q(u);
  CHECK(q.data() == "y" && q.query_id() == 3);
  CHECK(q.answer("ok"));
  q.edit("done");
  CHECK(f.calls[0].second["query_id"].integer() == 3 && f.calls[0].second["text"].str() == "ok");
  CHECK(f.calls[1].second["message_id"].integer() == 8);
}

// handlers

TEST(message_filters) {
  Fake f;
  std::vector<std::string> hits;
  f.on_message(MessageFilter{.command = "start"}, [&](Message& m) { hits.push_back("cmd:" + std::to_string(m.id())); });
  f.on_message(MessageFilter{.pattern = "^hel+o", .is_private = true},
               [&](Message& m) { hits.push_back("pat:" + std::to_string(m.id())); });
  f.on_message(MessageFilter{.outgoing = true, .edited = true},
               [&](Message& m) { hits.push_back("all:" + m.type() + ":" + std::to_string(m.id())); });
  auto send = [&](const std::string& text, const std::string& type, int id, const std::string& ct, bool out) {
    f.dispatch(f.update_from_json(incoming(text, type, id, ct, out)));
  };
  send("/start now", "new_message", 5, "private", false);
  send("/startx", "new_message", 6, "private", false);
  send("/start@bot", "new_message", 7, "private", false);
  send("hello", "new_message", 8, "group", false);
  send("hello", "new_message", 9, "private", false);
  send("hello", "new_message", 10, "private", true);
  send("edit", "message_edited", 11, "private", false);
  std::vector<std::string> want = {"cmd:5", "all:new_message:5", "all:new_message:6", "cmd:7", "all:new_message:7",
                                   "all:new_message:8", "pat:9", "all:new_message:9", "all:new_message:10",
                                   "all:message_edited:11"};
  CHECK(hits == want);
}

TEST(command_names_are_escaped) {
  Fake f;
  int n = 0;
  f.on_message(MessageFilter{.command = "a.b"}, [&](Message&) { ++n; });
  f.dispatch(f.update_from_json(incoming("/a.b")));
  f.dispatch(f.update_from_json(incoming("/axb")));
  CHECK(n == 1);
}

TEST(callback_and_generic_handlers) {
  Fake f;
  std::vector<std::string> seen;
  f.on_callback_query("y", [&](CallbackQuery& q) { seen.push_back("yes:" + q.data()); });
  f.on_callback_query([&](CallbackQuery& q) { seen.push_back("any:" + q.data()); });
  f.on_update("raw", [&](const Update& u) { seen.push_back("raw:" + u.raw()["name"].str()); });
  auto cb = [&](const std::string& d) { return f.update_from_json(R"({"type":"callback_query","data":{"text":")" + d + R"("}})"); };
  f.dispatch(cb("y"));
  f.dispatch(cb("n"));
  f.dispatch(f.update_from_json(R"({"type":"raw","name":"updateX"})"));
  CHECK((seen == std::vector<std::string>{"yes:y", "any:y", "any:n", "raw:updateX"}));
}

TEST(a_throwing_handler_is_reported_and_others_still_run) {
  Fake f;
  std::vector<std::string> errors;
  f.on_error = [&](const std::exception& e) { errors.push_back(e.what()); };
  std::vector<int64_t> ran;
  f.on_message([](Message&) { throw std::runtime_error("boom"); });
  f.on_message([&](Message& m) { ran.push_back(m.id()); });
  f.dispatch(f.update_from_json(incoming()));
  CHECK(errors.size() == 1 && errors[0] == "boom" && ran == std::vector<int64_t>{5});
}

TEST(run_dispatches_until_the_client_closes) {
  Fake f([](const std::string& m, const Json&) {
    if (m == "is_authorized") return Json::object({{"authorized", true}});
    return Json::object({{"id", 1}});
  });
  std::vector<int64_t> ids;
  f.on_message([&](Message& m) { ids.push_back(m.id()); });
  f.queued.push_back(f.update_from_json(incoming("a", "new_message", 1)));
  f.queued.push_back(f.update_from_json(incoming("b", "new_message", 2)));
  f.run();
  CHECK((ids == std::vector<int64_t>{1, 2}));
}

TEST(stop_ends_run_from_a_handler) {
  Fake f([](const std::string&, const Json&) { return Json::object({{"authorized", true}}); });
  int n = 0;
  f.on_message([&](Message&) { ++n; f.stop(); });
  for (int i = 0; i < 3; ++i) f.queued.push_back(f.update_from_json(incoming("x", "new_message", i)));
  f.run();
  CHECK(n == 1);
}

// login

static Json authorized(bool v) { return Json::object({{"authorized", v}}); }

TEST(start_bot_and_already_authorized) {
  Fake bot([](const std::string& m, const Json&) {
    if (m == "is_authorized") return authorized(false);
    if (m == "get_me") return Json::object({{"id", 5}, {"bot", true}});
    return Json::object({{"status", "ok"}});
  });
  StartOptions so;
  so.bot_token = "1:x";
  CHECK(bot.start(so)["bot"].boolean());
  CHECK((bot.methods() == std::vector<std::string>{"is_authorized", "bot_sign_in", "get_me"}));

  Fake authed([](const std::string& m, const Json&) { return m == "is_authorized" ? authorized(true) : Json::object({{"id", 1}}); });
  authed.start(so);
  CHECK((authed.methods() == std::vector<std::string>{"is_authorized", "get_me"}));
}

TEST(start_user_with_resend_wrong_code_and_password) {
  int sign_ins = 0;
  Fake f([&](const std::string& m, const Json& a) -> Json {
    if (m == "is_authorized") return authorized(false);
    if (m == "request_login_code" || m == "resend_code")
      return Json::object({{"status", "code_required"}, {"phone", "+1"}, {"phone_code_hash", "h"}});
    if (m == "sign_in") {
      if (++sign_ins == 1) throw AuthError(FG_ERR_AUTH, "wrong");
      return Json::object({{"status", "password_required"}, {"hint", "pet"}});
    }
    if (m == "check_password") {
      if (a["password"].str() != "good") throw AuthError(FG_ERR_AUTH, "wrong");
      return Json::object({{"status", "ok"}});
    }
    if (m == "get_me") return Json::object({{"id", 9}});
    throw std::runtime_error("unexpected " + m);
  });
  StartOptions so;
  so.phone = [] { return std::string("+1555"); };
  so.code = answers({"r", "111", "222"});
  so.password = answers({"bad", "good"});
  std::ostringstream quiet;
  auto* old = std::cerr.rdbuf(quiet.rdbuf());
  Json me = f.start(so);
  std::cerr.rdbuf(old);
  CHECK(me["id"].integer() == 9);
  CHECK((f.methods() == std::vector<std::string>{"is_authorized", "request_login_code", "resend_code", "sign_in",
                                                 "sign_in", "check_password", "check_password", "get_me"}));
}

TEST(start_gives_up_after_the_allowed_attempts) {
  Fake f([](const std::string& m, const Json&) -> Json {
    if (m == "is_authorized") return authorized(false);
    if (m == "request_login_code") return Json::object({{"status", "code_required"}});
    throw AuthError(FG_ERR_AUTH, "wrong");
  });
  StartOptions so;
  so.phone = [] { return std::string("+1"); };
  so.code = answers({"1", "2", "3", "4"});
  so.attempts = 3;
  std::ostringstream quiet;
  auto* old = std::cerr.rdbuf(quiet.rdbuf());
  CHECK_THROWS(f.start(so), AuthError);
  std::cerr.rdbuf(old);
  int sign_ins = 0;
  for (const auto& m : f.methods()) sign_ins += m == "sign_in";
  CHECK(sign_ins == 3);
}

TEST(start_with_a_qr_code) {
  int checks = 0;
  Fake f([&](const std::string& m, const Json&) -> Json {
    if (m == "is_authorized") return authorized(false);
    if (m == "qr_login") return Json::object({{"url", "tg://login?token=t"}});
    if (m == "qr_check") return Json::object({{"status", ++checks < 3 ? "pending" : "ok"}});
    return Json::object({{"id", 2}});
  });
  f.qr_poll_ms = 1;
  std::vector<std::string> shown;
  StartOptions so;
  so.qr = [&](const std::string& url) { shown.push_back(url); };
  f.start(so);
  CHECK((shown == std::vector<std::string>{"tg://login?token=t"}) && checks == 3);
}

TEST(login_helpers_send_the_right_arguments) {
  Fake f([](const std::string&, const Json&) { return Json::object({{"status", "code_required"}}); });
  f.resend_code("sms");
  f.sign_in_with("+1", "h", "123");
  f.request_login_code("+1");
  f.check_password("pw");
  CHECK(f.calls[0].second["reason"].str() == "sms");
  CHECK(f.calls[1].second["phone_code_hash"].str() == "h" && f.calls[1].second["code"].str() == "123");
  CHECK(f.calls[2].second["phone"].str() == "+1" && f.calls[3].second["password"].str() == "pw");
}

// generated API

TEST(generated_api_fills_defaults_and_passes_parameters) {
  Fake f;
  api::Api api(f);
  api.messages.get_history({.peer = "@telegram", .limit = 3});
  const Json& a = f.calls[0].second;
  CHECK(f.calls[0].first == "messages.getHistory" && a["peer"].str() == "@telegram" && a["limit"].integer() == 3);
  CHECK(a["offset_id"].integer() == 0 && a["hash"].integer() == 0);
  api.messages.send_message({.peer = 77, .message = "hi", .silent = true});
  const Json& b = f.calls[1].second;
  CHECK(b["peer"].integer() == 77 && b["message"].str() == "hi" && b["silent"].boolean() && !b.contains("no_webpage"));
  api.help.get_config();
  CHECK(f.calls[2].first == "help.getConfig");
  CHECK(api::kLayer > 200);
}

TEST(generated_api_converts_vectors_peers_and_bytes) {
  Fake f;
  api::Api api(f);
  api.users.get_users({.id = {Peer("@durov"), Peer(5)}});
  const Json& a = f.calls[0].second;
  CHECK(a["id"][0].str() == "@durov" && a["id"][1].integer() == 5);
  api.messages.get_messages({.id = {Json::object({{"_", "inputMessageID"}, {"id", 3}})}});
  CHECK(f.calls[1].second["id"][0]["_"].str() == "inputMessageID");
}

TEST(generated_calls_encode_for_real) {
  Client c(opts());
  Fake f([&](const std::string& m, const Json& a) {
    Json copy = a;
    copy.set("_", m);
    (void)c.encode(m, a);  // the library accepts exactly what the generated code produces
    return Json::object();
  });
  api::Api api(f);
  api.users.get_users({.id = {Peer("inputUserSelf")}});
  api.messages.get_history({.peer = "inputPeerSelf", .limit = 5});
  CHECK(f.calls.size() == 2);
}

int main() {
  for (const Case& c : tests()) {
    g_test = c.name;
    try {
      c.fn();
    } catch (const std::exception& e) {
      ++g_failed;
      std::cout << "FAIL [" << c.name << "] threw: " << e.what() << "\n";
    }
  }
  std::cout << tests().size() << " tests, " << g_checks << " checks, " << g_failed << " failed\n";
  return g_failed == 0 ? 0 : 1;
}
