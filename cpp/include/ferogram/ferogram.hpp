// C++17 wrapper around the ferogram C ABI. Header only; link with libferogram_ffi.
#pragma once

#include <atomic>
#include <exception>
#include <functional>
#include <future>
#include <iostream>
#include <memory>
#include <optional>
#include <chrono>
#include <regex>
#include <string>
#include <string_view>
#include <thread>
#include <type_traits>
#include <vector>

#include "ferogram.h"
#include "ferogram/json.hpp"

namespace ferogram {

// errors

class Error : public std::runtime_error {
 public:
  Error(int code, const std::string& message, int rpc_code = 0)
      : std::runtime_error(message), code_(code), rpc_code_(rpc_code) {}

  /// The FG_ERR_* status code.
  int code() const { return code_; }
  /// Telegram's error code (420, 400, ...) for RPC errors, else 0.
  int rpc_code() const { return rpc_code_; }

  /// Seconds Telegram asked us to wait, for FLOOD_WAIT errors.
  std::optional<int> flood_wait() const {
    std::string m = what();
    size_t at = m.find("FLOOD_WAIT");
    if (at == std::string::npos) return std::nullopt;
    at = m.find_first_of("0123456789", at);
    if (at == std::string::npos) return std::nullopt;
    return std::atoi(m.c_str() + at);
  }

 private:
  int code_;
  int rpc_code_;
};

namespace detail {
/// The binding needs the ABI it was written for.
inline void check_abi(uint32_t actual, uint32_t expected) {
  if (actual != expected) {
    throw Error(FG_ERR_OTHER, "library ABI is " + std::to_string(actual) + ", this binding needs " +
                                  std::to_string(expected) + "; use a matching ferogram-ffi release");
  }
}
}  // namespace detail

class RpcError : public Error { using Error::Error; };
/// Wrong code or password, or sign-up required. Wrong codes can be retried.
class AuthError : public Error { using Error::Error; };
class NotConnectedError : public Error { using Error::Error; };
/// The client was closed.
class ClosedError : public Error { using Error::Error; };

inline std::exception_ptr make_exception(int code, const std::string& message, int rpc_code = 0) {
  switch (code) {
    case FG_ERR_RPC: return std::make_exception_ptr(RpcError(code, message, rpc_code));
    case FG_ERR_AUTH: return std::make_exception_ptr(AuthError(code, message, rpc_code));
    case FG_ERR_NOT_CONNECTED: return std::make_exception_ptr(NotConnectedError(code, message, rpc_code));
    case FG_ERR_CLOSED: return std::make_exception_ptr(ClosedError(code, message, rpc_code));
    default: return std::make_exception_ptr(Error(code, message, rpc_code));
  }
}

// values

/// "@name", "me", a numeric id, a phone number, a t.me link, or a TL InputPeer object.
class Peer {
 public:
  Peer(const char* v) : json_(v) {}
  Peer(std::string v) : json_(std::move(v)) {}
  Peer(std::string_view v) : json_(v) {}
  template <class T, std::enable_if_t<std::is_integral_v<T>, int> = 0>
  Peer(T v) : json_(static_cast<int64_t>(v)) {}
  Peer(Json v) : json_(std::move(v)) {}
  const Json& json() const { return json_; }

 private:
  Json json_;
};

inline std::string base64(const std::vector<uint8_t>& in) {
  static const char* t = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  std::string out;
  size_t i = 0;
  for (; i + 2 < in.size(); i += 3) {
    uint32_t n = (in[i] << 16) | (in[i + 1] << 8) | in[i + 2];
    out += t[n >> 18]; out += t[(n >> 12) & 63]; out += t[(n >> 6) & 63]; out += t[n & 63];
  }
  if (i + 1 == in.size()) {
    uint32_t n = in[i] << 16;
    out += t[n >> 18]; out += t[(n >> 12) & 63]; out += "==";
  } else if (i + 2 == in.size()) {
    uint32_t n = (in[i] << 16) | (in[i + 1] << 8);
    out += t[n >> 18]; out += t[(n >> 12) & 63]; out += t[(n >> 6) & 63]; out += '=';
  }
  return out;
}

struct Button {
  Button() = default;
  explicit Button(std::string label) : text(std::move(label)) {}

  std::string text;
  std::optional<std::string> data;       // callback data, up to 64 bytes
  std::optional<std::string> url;
  std::optional<std::string> web_app;    // URL of a web app to open
  std::optional<std::string> copy_text;  // text copied to the clipboard

  static Button callback(std::string text, std::string data) { Button b(std::move(text)); b.data = std::move(data); return b; }
  static Button link(std::string text, std::string url) { Button b(std::move(text)); b.url = std::move(url); return b; }
  static Button webapp(std::string text, std::string url) { Button b(std::move(text)); b.web_app = std::move(url); return b; }
  static Button copy(std::string text, std::string copied) { Button b(std::move(text)); b.copy_text = std::move(copied); return b; }

  Json to_json() const {
    Json j = Json::object({{"text", text}});
    if (data) j.set("data", *data);
    if (url) j.set("url", *url);
    if (web_app) j.set("web_app", *web_app);
    if (copy_text) j.set("copy_text", *copy_text);
    return j;
  }
};

struct SendOptions {
  std::optional<int> reply_to;
  std::optional<bool> silent;
  std::optional<bool> no_webpage;
  std::optional<bool> noforwards;
  /// "markdown" or "html"; needs a library built with the parsers feature.
  std::optional<std::string> parse_mode;
  std::vector<std::vector<Button>> buttons;
};

struct FileOptions : SendOptions {
  std::optional<std::string> caption;
  bool as_photo = false;  // send as a compressed photo instead of a document
};

struct ForwardOptions {
  bool silent = false;
  bool drop_author = false;
  bool drop_media_captions = false;
  bool noforwards = false;
  std::optional<int> reply_to;
};

namespace detail {

inline void add(Json& args, const SendOptions& o) {
  if (o.reply_to) args.set("reply_to", *o.reply_to);
  if (o.silent) args.set("silent", *o.silent);
  if (o.no_webpage) args.set("no_webpage", *o.no_webpage);
  if (o.noforwards) args.set("noforwards", *o.noforwards);
  if (o.parse_mode) args.set("parse_mode", *o.parse_mode);
  if (!o.buttons.empty()) {
    Json rows = Json::array();
    for (const auto& row : o.buttons) {
      Json r = Json::array();
      for (const Button& b : row) r.push_back(b.to_json());
      rows.push_back(std::move(r));
    }
    args.set("buttons", std::move(rows));
  }
}

inline void add(Json& args, const ForwardOptions& o) {
  if (o.silent) args.set("silent", true);
  if (o.drop_author) args.set("drop_author", true);
  if (o.drop_media_captions) args.set("drop_media_captions", true);
  if (o.noforwards) args.set("noforwards", true);
  if (o.reply_to) args.set("reply_to", *o.reply_to);
}

struct Buf {
  fg_buf b{};
  Buf() = default;
  Buf(const Buf&) = delete;
  Buf& operator=(const Buf&) = delete;
  ~Buf() { fg_buf_free(&b); }
  std::string_view view() const { return std::string_view(reinterpret_cast<const char*>(b.data), b.len); }
  std::vector<uint8_t> bytes() const { return std::vector<uint8_t>(b.data, b.data + b.len); }
};

struct AsyncCall {
  std::promise<Json> promise;
};

inline void on_call(void* ud, int32_t status, const uint8_t* data, size_t len) {
  std::unique_ptr<AsyncCall> call(static_cast<AsyncCall*>(ud));
  try {
    std::string_view text(reinterpret_cast<const char*>(data), data ? len : 0);
    if (status < 0) {
      Json e = Json::parse(text);
      call->promise.set_exception(
          make_exception(status, e["message"].str(), static_cast<int>(e["rpc_code"].integer())));
    } else {
      call->promise.set_value(Json::parse(text));
    }
  } catch (...) {
    try {
      call->promise.set_exception(std::current_exception());
    } catch (...) {
    }
  }
}

inline std::string prompt(const std::string& label) {
  std::cout << label << std::flush;
  std::string line;
  std::getline(std::cin, line);
  size_t b = line.find_first_not_of(" \t\r\n"), e = line.find_last_not_of(" \t\r\n");
  return b == std::string::npos ? "" : line.substr(b, e - b + 1);
}

}  // namespace detail

/// Anything that can run a named method; the generated API is written against this.
class Caller {
 public:
  virtual ~Caller() = default;
  virtual Json call(std::string_view method, const Json& args = Json::object()) = 0;
};

class Client;

// updates

class Update {
 public:
  Update(Client* client, Json raw) : client_(client), raw_(std::move(raw)) {}
  /// "new_message", "callback_query", "raw", ...
  std::string type() const { return raw_["type"].str(); }
  /// The complete update as the library delivered it.
  const Json& raw() const { return raw_; }
  Client& client() const { return *client_; }

 protected:
  Client* client_;
  Json raw_;
};

class Message : public Update {
 public:
  Message(const Update& u) : Update(u) {}
  Message(Client* client, Json raw) : Update(client, std::move(raw)) {}

  int64_t id() const { return raw_["id"].integer(); }
  int64_t chat_id() const { return raw_["chat_id"].integer(); }
  std::string chat_type() const { return raw_["chat_type"].str(); }
  int64_t sender_id() const { return raw_["sender_id"].integer(); }
  std::string text() const { return raw_["text"].str(); }
  int64_t date() const { return raw_["date"].integer(); }
  bool outgoing() const { return raw_["outgoing"].boolean(); }

  /// Sends text in this chat, quoting this message.
  Message reply(const std::string& text, SendOptions opts = {}) const;
  /// Sends text in this chat without quoting.
  Message respond(const std::string& text, const SendOptions& opts = {}) const;
  Json edit(const std::string& text, const SendOptions& opts = {}) const;
  Json remove(bool revoke = true) const;
  std::vector<Message> forward_to(const Peer& peer, const ForwardOptions& opts = {}) const;
};

class CallbackQuery : public Update {
 public:
  CallbackQuery(const Update& u) : Update(u) {}

  int64_t query_id() const { return raw_["query_id"].integer(); }
  int64_t chat_id() const { return raw_["chat_id"].integer(); }
  int64_t user_id() const { return raw_["user_id"].integer(); }
  int64_t message_id() const { return raw_["message_id"].integer(); }
  /// The button's callback data as text.
  std::string data() const { return raw_["data"]["text"].str(); }

  bool answer(const std::string& text = "", bool alert = false) const;
  Json edit(const std::string& text, const SendOptions& opts = {}) const;
};

struct MessageFilter {
  /// Matches /name and /name@bot.
  std::optional<std::string> command;
  /// ECMAScript regular expression searched in the text.
  std::optional<std::string> pattern;
  /// true for private chats only, false to exclude them.
  std::optional<bool> is_private;
  /// Include the account's own messages.
  bool outgoing = false;
  /// Also deliver edited messages.
  bool edited = false;
};

struct StartOptions {
  std::string bot_token;
  /// Answer the prompts of a user login. They default to reading standard input.
  /// A code of "r" asks Telegram to send it again.
  std::function<std::string()> phone, code, password;
  /// Log in with a QR code: called with the login URL, again when it renews.
  std::function<void(const std::string&)> qr;
  /// Wrong codes or passwords allowed before giving up.
  int attempts = 5;
};

struct ClientOptions {
  int32_t api_id = 0;
  std::string api_hash;
  /// Session file path.
  std::string session;
  /// A session exported by export_session_string().
  std::string session_string;
  std::string bot_token;
  /// Extra library settings such as socks5, dc_addr, catch_up or pfs.
  Json config = Json::object();
};

class Client : public Caller {
 public:
  explicit Client(const ClientOptions& opts) : bot_token_(opts.bot_token) {
    detail::check_abi(fg_abi_version(), FG_ABI_VERSION);
    Json cfg = opts.config.is_object() ? opts.config : Json::object();
    cfg.set("api_id", opts.api_id).set("api_hash", opts.api_hash);
    if (!opts.session.empty()) cfg.set("session_path", opts.session);
    if (!opts.session_string.empty()) cfg.set("session_string", opts.session_string);
    int32_t rc = fg_client_new(cfg.dump().c_str(), &handle_);
    if (rc < 0) std::rethrow_exception(last_error(rc));
  }

  Client(const Client&) = delete;
  Client& operator=(const Client&) = delete;
  ~Client() override { close(); }

  /// Receives errors thrown by handlers. Defaults to printing them on stderr.
  std::function<void(const std::exception&)> on_error = [](const std::exception& e) {
    std::cerr << "ferogram handler error: " << e.what() << "\n";
  };
  /// Milliseconds between QR polls inside start().
  int qr_poll_ms = 1000;

  const char* native_version() const { return fg_version(); }

  // connection

  virtual void connect() {
    if (connected_) return;
    check(fg_connect(handle()));
    connected_ = true;
  }

  std::future<Json> connect_async() {
    auto call = std::make_unique<detail::AsyncCall>();
    std::future<Json> f = call->promise.get_future();
    int32_t rc = fg_connect_async(handle(), &detail::on_call, call.get());
    if (rc < 0) std::rethrow_exception(last_error(rc));
    call.release();
    connected_ = true;
    return f;
  }

  /// Disconnects and releases the native client. Safe to call twice.
  void close() {
    stop_ = true;
    fg_client* h = handle_;
    handle_ = nullptr;
    connected_ = false;
    if (h) {
      fg_shutdown(h);
      fg_client_free(h);
    }
  }

  // calls

  /// Calls a method by name (a friendly one such as "get_me", or any TL function) and parses
  /// the reply. Null arguments are dropped.
  Json call(std::string_view method, const Json& args = Json::object()) override {
    detail::Buf out;
    std::string m(method), a = args.dump();
    check(fg_call(handle(), m.c_str(), a.c_str(), &out.b));
    return Json::parse(out.view());
  }

  /// Like call(), but completes through the library's own async path, so no thread waits.
  std::future<Json> call_async(std::string_view method, const Json& args = Json::object()) {
    auto call = std::make_unique<detail::AsyncCall>();
    std::future<Json> f = call->promise.get_future();
    std::string m(method), a = args.dump();
    int32_t rc = fg_call_async(handle(), m.c_str(), a.c_str(), &detail::on_call, call.get());
    if (rc < 0) std::rethrow_exception(last_error(rc));
    call.release();
    return f;
  }

  /// Sends serialized TL bytes and returns the raw TL reply.
  std::vector<uint8_t> invoke(const std::vector<uint8_t>& request) {
    detail::Buf out;
    check(fg_invoke(handle(), request.data(), request.size(), &out.b));
    return out.bytes();
  }

  /// Serializes a TL function without a connection.
  std::vector<uint8_t> encode(const std::string& function, Json args = Json::object()) {
    args.set("_", function);
    detail::Buf out;
    check(fg_tl_encode(args.dump().c_str(), &out.b));
    return out.bytes();
  }

  Json decode(const std::string& function, const std::vector<uint8_t>& data) {
    detail::Buf out;
    check(fg_tl_decode(function.c_str(), data.data(), data.size(), &out.b));
    return Json::parse(out.view());
  }

  // login

  bool is_authorized() { return call("is_authorized")["authorized"].boolean(); }
  Json bot_sign_in(const std::string& token) { return call("bot_sign_in", Json::object({{"token", token}})); }
  Json request_login_code(const std::string& phone) { return call("request_login_code", Json::object({{"phone", phone}})); }
  Json resend_code(const std::string& reason = "") {
    Json a = Json::object();
    if (!reason.empty()) a.set("reason", reason);
    return call("resend_code", a);
  }
  /// A wrong code throws AuthError and can be retried.
  Json sign_in(const std::string& code) { return call("sign_in", Json::object({{"code", code}})); }
  /// Continues a login started elsewhere, with the values from request_login_code().
  Json sign_in_with(const std::string& phone, const std::string& phone_code_hash, const std::string& code) {
    return call("sign_in", Json::object({{"phone", phone}, {"phone_code_hash", phone_code_hash}, {"code", code}}));
  }
  Json check_password(const std::string& password) { return call("check_password", Json::object({{"password", password}})); }
  /// Starts a QR login. Show the returned "url" as a QR code and poll qr_check().
  Json qr_login() { return call("qr_login"); }
  Json qr_check() { return call("qr_check"); }

  /// Connects and logs in if the session is not authorized, prompting on the terminal for
  /// anything not given.
  Json start(const StartOptions& opts = {}) {
    connect();
    if (is_authorized()) return get_me();
    const std::string& token = opts.bot_token.empty() ? bot_token_ : opts.bot_token;
    if (!token.empty()) {
      bot_sign_in(token);
      return get_me();
    }
    Json result = opts.qr ? login_qr(opts.qr) : login_phone(opts);
    if (result["status"].str() == "password_required") login_password(opts, result["hint"].str());
    return get_me();
  }

  Json get_me() { return call("get_me"); }
  std::string export_session_string() { return call("export_session_string")["session"].str(); }
  void save_session() { call("save_session"); }
  bool sign_out() { return call("sign_out")["signed_out"].boolean(); }

  // messages

  Message send_message(const Peer& peer, const std::string& text, const SendOptions& opts = {}) {
    Json a = Json::object({{"peer", peer.json()}, {"text", text}});
    detail::add(a, opts);
    return Message(this, call("send_message", a));
  }

  Message send_file(const Peer& peer, const std::string& path, const FileOptions& opts = {}) {
    Json a = Json::object({{"peer", peer.json()}, {"path", path}});
    detail::add(a, static_cast<const SendOptions&>(opts));
    if (opts.caption) a.set("caption", *opts.caption);
    if (opts.as_photo) a.set("as_photo", true);
    return Message(this, call("send_file", a));
  }

  Json edit_message(const Peer& peer, int64_t message_id, const std::string& text, const SendOptions& opts = {}) {
    Json a = Json::object({{"peer", peer.json()}, {"message_id", message_id}, {"text", text}});
    detail::add(a, opts);
    return call("edit_message", a);
  }

  /// Channels need `peer`.
  Json delete_messages(const std::vector<int64_t>& ids, std::optional<Peer> peer = std::nullopt, bool revoke = true) {
    Json a = Json::object({{"ids", int_array(ids)}, {"revoke", revoke}});
    if (peer) a.set("peer", peer->json());
    return call("delete_messages", a);
  }

  std::vector<Message> forward_messages(const Peer& to, const Peer& from, const std::vector<int64_t>& ids,
                                        const ForwardOptions& opts = {}) {
    Json a = Json::object({{"to", to.json()}, {"from", from.json()}, {"ids", int_array(ids)}});
    detail::add(a, opts);
    return messages(call("forward_messages", a));
  }

  std::vector<Message> get_history(const Peer& peer, int limit = 20, int offset_id = 0, int add_offset = 0) {
    Json a = Json::object({{"peer", peer.json()}, {"limit", limit}});
    if (offset_id) a.set("offset_id", offset_id);
    if (add_offset) a.set("add_offset", add_offset);
    return messages(call("get_history", a));
  }

  std::vector<Message> get_messages(const Peer& peer, const std::vector<int64_t>& ids) {
    return messages(call("get_messages", Json::object({{"peer", peer.json()}, {"ids", int_array(ids)}})));
  }

  bool answer_callback(int64_t query_id, const std::string& text = "", bool alert = false) {
    Json a = Json::object({{"query_id", query_id}, {"alert", alert}});
    if (!text.empty()) a.set("text", text);
    return call("answer_callback", a)["answered"].boolean();
  }

  /// Looks a peer up; "input" is the TL InputPeer that raw calls need.
  Json resolve_peer(const Peer& peer) { return call("resolve_peer", Json::object({{"peer", peer.json()}})); }

  // updates

  /// The next update, or nothing if none arrived within timeout_ms.
  virtual std::optional<Update> next_update(int timeout_ms = 5000) {
    detail::Buf out;
    int32_t rc = check(fg_next_update(handle(), timeout_ms, &out.b));
    if (rc == FG_TIMEOUT) return std::nullopt;
    return wrap(Json::parse(out.view()));
  }

  /// Wraps one update as delivered by the library, for tests and replayed logs.
  Update update_from_json(std::string_view json) { return wrap(Json::parse(json)); }

  void on_message(std::function<void(Message&)> handler) { on_message(MessageFilter{}, std::move(handler)); }

  void on_message(const MessageFilter& f, std::function<void(Message&)> handler) {
    std::optional<std::regex> command, pattern;
    if (f.command) command = std::regex("^/" + escape(*f.command) + "(@\\w+)?(\\s|$)");
    if (f.pattern) pattern = std::regex(*f.pattern);
    Handler h;
    h.types = f.edited ? std::vector<std::string>{"new_message", "message_edited"}
                       : std::vector<std::string>{"new_message"};
    h.match = [f, command, pattern](const Update& u) {
      Message m(u);
      std::string text = m.text();
      return (f.outgoing || !m.outgoing()) &&
             (!f.is_private || (m.chat_type() == "private") == *f.is_private) &&
             (!command || std::regex_search(text, *command)) &&
             (!pattern || std::regex_search(text, *pattern));
    };
    h.fn = [handler](const Update& u) {
      Message m(u);
      handler(m);
    };
    handlers_.push_back(std::move(h));
  }

  void on_callback_query(std::function<void(CallbackQuery&)> handler) {
    add_callback(std::nullopt, std::move(handler));
  }

  /// Handles presses of buttons whose data is exactly `data`.
  void on_callback_query(const std::string& data, std::function<void(CallbackQuery&)> handler) {
    add_callback(data, std::move(handler));
  }

  /// Handles any update type, such as "message_deleted" or "raw".
  void on_update(const std::string& type, std::function<void(const Update&)> handler) {
    Handler h;
    h.types = {type};
    h.match = [](const Update&) { return true; };
    h.fn = std::move(handler);
    handlers_.push_back(std::move(h));
  }

  /// Runs the matching handlers for one update. Exceptions go to on_error.
  void dispatch(const Update& update) {
    std::string type = update.type();
    for (const Handler& h : handlers_) {
      bool wanted = false;
      for (const std::string& t : h.types) wanted = wanted || t == type;
      if (!wanted || !h.match(update)) continue;
      try {
        h.fn(update);
      } catch (const std::exception& e) {
        on_error(e);
      }
    }
  }

  /// Logs in if needed, then dispatches updates in this thread until stop() or close().
  void run(const StartOptions& opts = {}) {
    start(opts);
    stop_ = false;
    while (!stop_) {
      std::optional<Update> u;
      try {
        u = next_update(1000);
      } catch (const ClosedError&) {
        break;
      }
      if (u) dispatch(*u);
    }
  }

  /// Makes run() return. Safe to call from a handler or another thread.
  void stop() { stop_ = true; }

 private:
  struct Handler {
    std::vector<std::string> types;
    std::function<bool(const Update&)> match;
    std::function<void(const Update&)> fn;
  };

  static std::exception_ptr last_error(int32_t rc) {
    return make_exception(rc, fg_last_error_message(), fg_last_rpc_code());
  }

  int32_t check(int32_t rc) {
    if (rc < 0) std::rethrow_exception(last_error(rc));
    return rc;
  }

  fg_client* handle() {
    if (!handle_) throw ClosedError(FG_ERR_CLOSED, "client is closed");
    return handle_;
  }

  Update wrap(Json raw) {
    std::string type = raw["type"].str();
    if (type == "new_message" || type == "message_edited") return Message(this, std::move(raw));
    if (type == "callback_query") return CallbackQuery(Update(this, std::move(raw)));
    return Update(this, std::move(raw));
  }

  std::vector<Message> messages(const Json& reply) {
    std::vector<Message> out;
    if (reply["messages"].is_array()) {
      for (const Json& m : reply["messages"].elements()) out.emplace_back(this, m);
    }
    return out;
  }

  static Json int_array(const std::vector<int64_t>& ids) {
    Json a = Json::array();
    for (int64_t id : ids) a.push_back(id);
    return a;
  }

  static std::string escape(const std::string& s) {
    static const std::regex special(R"([.^$|()\[\]{}*+?\\])");
    return std::regex_replace(s, special, R"(\$&)");
  }

  void add_callback(std::optional<std::string> data, std::function<void(CallbackQuery&)> handler) {
    Handler h;
    h.types = {"callback_query"};
    h.match = [data](const Update& u) { return !data || CallbackQuery(u).data() == *data; };
    h.fn = [handler](const Update& u) {
      CallbackQuery q(u);
      handler(q);
    };
    handlers_.push_back(std::move(h));
  }

  Json login_phone(const StartOptions& o) {
    std::string phone = o.phone ? o.phone() : detail::prompt("phone: ");
    Json result = request_login_code(phone);
    int wrong = 0;
    while (result["status"].str() == "code_required") {
      std::string entered = o.code ? o.code() : detail::prompt("code (r = resend): ");
      if (entered == "r" || entered == "R") {
        result = resend_code();
        continue;
      }
      try {
        result = sign_in(entered);
      } catch (const AuthError&) {
        if (++wrong >= o.attempts) throw;
        std::cerr << "wrong code, try again\n";
      }
    }
    return result;
  }

  Json login_qr(const std::function<void(const std::string&)>& show) {
    std::string shown;
    for (;;) {
      std::string url = qr_login()["url"].str();
      if (url != shown) {
        shown = url;
        show(url);
      }
      for (int i = 0; i < 5; ++i) {
        std::this_thread::sleep_for(std::chrono::milliseconds(qr_poll_ms));
        Json r = qr_check();
        if (r["status"].str() != "pending") return r;
      }
    }
  }

  void login_password(const StartOptions& o, const std::string& hint) {
    std::string label = "2FA password" + (hint.empty() ? "" : " (hint: " + hint + ")") + ": ";
    int wrong = 0;
    for (;;) {
      std::string pw = o.password ? o.password() : detail::prompt(label);
      try {
        check_password(pw);
        return;
      } catch (const AuthError&) {
        if (++wrong >= o.attempts) throw;
        std::cerr << "wrong password, try again\n";
      }
    }
  }

  fg_client* handle_ = nullptr;
  bool connected_ = false;
  std::atomic<bool> stop_{false};
  std::string bot_token_;
  std::vector<Handler> handlers_;
};

// Message and CallbackQuery methods that need the complete Client.

inline Message Message::reply(const std::string& text, SendOptions opts) const {
  opts.reply_to = static_cast<int>(id());
  return client_->send_message(chat_id(), text, opts);
}

inline Message Message::respond(const std::string& text, const SendOptions& opts) const {
  return client_->send_message(chat_id(), text, opts);
}

inline Json Message::edit(const std::string& text, const SendOptions& opts) const {
  return client_->edit_message(chat_id(), id(), text, opts);
}

inline Json Message::remove(bool revoke) const {
  return client_->delete_messages({id()}, Peer(chat_id()), revoke);
}

inline std::vector<Message> Message::forward_to(const Peer& peer, const ForwardOptions& opts) const {
  return client_->forward_messages(peer, chat_id(), {id()}, opts);
}

inline bool CallbackQuery::answer(const std::string& text, bool alert) const {
  return client_->answer_callback(query_id(), text, alert);
}

inline Json CallbackQuery::edit(const std::string& text, const SendOptions& opts) const {
  return client_->edit_message(chat_id(), message_id(), text, opts);
}

}  // namespace ferogram
