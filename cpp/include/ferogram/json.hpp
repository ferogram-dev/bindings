#pragma once

#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <initializer_list>
#include <map>
#include <memory>
#include <stdexcept>
#include <string>
#include <string_view>
#include <type_traits>
#include <utility>
#include <vector>

namespace ferogram {

class JsonError : public std::runtime_error {
 public:
  using std::runtime_error::runtime_error;
};

/// A JSON value. Objects keep their keys sorted. Integers are int64_t.
class Json {
 public:
  enum class Type { Null, Bool, Int, Double, String, Array, Object };
  using Array = std::vector<Json>;
  using Object = std::map<std::string, Json>;

  Json() = default;
  Json(std::nullptr_t) {}
  Json(bool v) : type_(Type::Bool), bool_(v) {}
  Json(const char* v) : type_(Type::String), str_(v) {}
  Json(std::string v) : type_(Type::String), str_(std::move(v)) {}
  Json(std::string_view v) : type_(Type::String), str_(v) {}
  template <class T, std::enable_if_t<std::is_integral_v<T> && !std::is_same_v<T, bool>, int> = 0>
  Json(T v) : type_(Type::Int), int_(static_cast<int64_t>(v)) {}
  template <class T, std::enable_if_t<std::is_floating_point_v<T>, int> = 0>
  Json(T v) : type_(Type::Double), dbl_(static_cast<double>(v)) {}

  Json(const Json& o);
  Json(Json&& o) noexcept;
  Json& operator=(const Json& o);
  Json& operator=(Json&& o) noexcept;
  ~Json();

  static Json array();
  static Json array(std::initializer_list<Json> items);
  static Json object();
  static Json object(std::initializer_list<std::pair<std::string, Json>> members);

  /// Throws JsonError on malformed input.
  static Json parse(std::string_view text);

  Type type() const { return type_; }
  bool is_null() const { return type_ == Type::Null; }
  bool is_bool() const { return type_ == Type::Bool; }
  bool is_int() const { return type_ == Type::Int; }
  bool is_number() const { return type_ == Type::Int || type_ == Type::Double; }
  bool is_string() const { return type_ == Type::String; }
  bool is_array() const { return type_ == Type::Array; }
  bool is_object() const { return type_ == Type::Object; }

  /// Value or `fallback` when the type does not match. Numeric strings count as numbers,
  /// because the library writes 64-bit values above 2^53 as strings.
  std::string str(std::string fallback = "") const;
  int64_t integer(int64_t fallback = 0) const;
  double number(double fallback = 0) const;
  bool boolean(bool fallback = false) const;

  size_t size() const;
  bool contains(std::string_view key) const;

  /// Reading never modifies the value: missing keys and indexes give a null value, so
  /// `reply["a"]["b"][0]` is safe on any reply.
  const Json& operator[](std::string_view key) const;
  const Json& operator[](size_t index) const;

  /// Sets a key, turning a null value into an object. Returns *this for chaining.
  Json& set(std::string_view key, Json v);

  /// Appends, turning a null value into an array.
  void push_back(Json v);

  /// Throws JsonError unless the value is an array / object.
  const Array& elements() const;
  const Object& items() const;

  std::string dump() const;

  friend bool operator==(const Json& a, const Json& b);
  friend bool operator!=(const Json& a, const Json& b) { return !(a == b); }

 private:
  void write(std::string& out) const;

  Type type_ = Type::Null;
  bool bool_ = false;
  int64_t int_ = 0;
  double dbl_ = 0;
  std::string str_;
  std::unique_ptr<Array> arr_;
  std::unique_ptr<Object> obj_;
};

namespace detail {

inline void append_utf8(std::string& out, uint32_t cp) {
  if (cp < 0x80) {
    out += static_cast<char>(cp);
  } else if (cp < 0x800) {
    out += static_cast<char>(0xC0 | (cp >> 6));
    out += static_cast<char>(0x80 | (cp & 0x3F));
  } else if (cp < 0x10000) {
    out += static_cast<char>(0xE0 | (cp >> 12));
    out += static_cast<char>(0x80 | ((cp >> 6) & 0x3F));
    out += static_cast<char>(0x80 | (cp & 0x3F));
  } else {
    out += static_cast<char>(0xF0 | (cp >> 18));
    out += static_cast<char>(0x80 | ((cp >> 12) & 0x3F));
    out += static_cast<char>(0x80 | ((cp >> 6) & 0x3F));
    out += static_cast<char>(0x80 | (cp & 0x3F));
  }
}

inline void quote(std::string& out, const std::string& s) {
  out += '"';
  for (unsigned char c : s) {
    switch (c) {
      case '"': out += "\\\""; break;
      case '\\': out += "\\\\"; break;
      case '\n': out += "\\n"; break;
      case '\r': out += "\\r"; break;
      case '\t': out += "\\t"; break;
      default:
        if (c < 0x20) {
          char buf[8];
          std::snprintf(buf, sizeof buf, "\\u%04x", c);
          out += buf;
        } else {
          out += static_cast<char>(c);
        }
    }
  }
  out += '"';
}

class Parser {
 public:
  explicit Parser(std::string_view s) : s_(s) {}

  Json document() {
    skip();
    Json v = value(0);
    skip();
    if (i_ != s_.size()) fail("trailing data");
    return v;
  }

 private:
  [[noreturn]] void fail(const char* msg) const {
    throw JsonError(std::string(msg) + " at offset " + std::to_string(i_));
  }

  char peek() const {
    if (i_ >= s_.size()) fail("unexpected end of JSON");
    return s_[i_];
  }

  void skip() {
    while (i_ < s_.size() && (s_[i_] == ' ' || s_[i_] == '\n' || s_[i_] == '\t' || s_[i_] == '\r')) ++i_;
  }

  Json value(int depth) {
    if (depth > 512) fail("nesting too deep");
    char c = peek();
    if (c == '{') return object(depth);
    if (c == '[') return array(depth);
    if (c == '"') return Json(string());
    if (c == 't') return literal("true", Json(true));
    if (c == 'f') return literal("false", Json(false));
    if (c == 'n') return literal("null", Json());
    if (c == '-' || (c >= '0' && c <= '9')) return number();
    fail("unexpected character");
  }

  Json literal(std::string_view word, Json v) {
    if (s_.substr(i_, word.size()) != word) fail("bad literal");
    i_ += word.size();
    return v;
  }

  Json object(int depth) {
    ++i_;
    Json out = Json::object();
    skip();
    if (peek() == '}') {
      ++i_;
      return out;
    }
    for (;;) {
      skip();
      if (peek() != '"') fail("expected a key");
      std::string key = string();
      skip();
      if (peek() != ':') fail("expected ':'");
      ++i_;
      skip();
      out.set(key, value(depth + 1));
      skip();
      char c = peek();
      ++i_;
      if (c == '}') return out;
      if (c != ',') fail("expected ',' or '}'");
    }
  }

  Json array(int depth) {
    ++i_;
    Json out = Json::array();
    skip();
    if (peek() == ']') {
      ++i_;
      return out;
    }
    for (;;) {
      skip();
      out.push_back(value(depth + 1));
      skip();
      char c = peek();
      ++i_;
      if (c == ']') return out;
      if (c != ',') fail("expected ',' or ']'");
    }
  }

  uint32_t hex4() {
    if (i_ + 4 > s_.size()) fail("bad \\u escape");
    uint32_t v = 0;
    for (int k = 0; k < 4; ++k) {
      char c = s_[i_++];
      v <<= 4;
      if (c >= '0' && c <= '9') v |= c - '0';
      else if (c >= 'a' && c <= 'f') v |= c - 'a' + 10;
      else if (c >= 'A' && c <= 'F') v |= c - 'A' + 10;
      else fail("bad \\u escape");
    }
    return v;
  }

  std::string string() {
    ++i_;
    std::string out;
    for (;;) {
      char c = peek();
      ++i_;
      if (c == '"') return out;
      if (c != '\\') {
        out += c;
        continue;
      }
      char e = peek();
      ++i_;
      switch (e) {
        case '"': out += '"'; break;
        case '\\': out += '\\'; break;
        case '/': out += '/'; break;
        case 'b': out += '\b'; break;
        case 'f': out += '\f'; break;
        case 'n': out += '\n'; break;
        case 'r': out += '\r'; break;
        case 't': out += '\t'; break;
        case 'u': {
          uint32_t cp = hex4();
          if (cp >= 0xD800 && cp < 0xDC00 && s_.substr(i_, 2) == "\\u") {
            i_ += 2;
            uint32_t low = hex4();
            if (low < 0xDC00 || low > 0xDFFF) fail("bad surrogate pair");
            cp = 0x10000 + ((cp - 0xD800) << 10) + (low - 0xDC00);
          }
          append_utf8(out, cp);
          break;
        }
        default: fail("bad escape");
      }
    }
  }

  Json number() {
    size_t start = i_;
    bool real = false;
    while (i_ < s_.size()) {
      char c = s_[i_];
      if (c == '.' || c == 'e' || c == 'E') real = true;
      else if (!(c == '-' || c == '+' || (c >= '0' && c <= '9'))) break;
      ++i_;
    }
    std::string t(s_.substr(start, i_ - start));
    if (!real) {
      char* end = nullptr;
      errno = 0;
      long long v = std::strtoll(t.c_str(), &end, 10);
      if (errno == 0 && end == t.c_str() + t.size()) return Json(static_cast<int64_t>(v));
    }
    char* end = nullptr;
    double d = std::strtod(t.c_str(), &end);
    if (end != t.c_str() + t.size()) fail("bad number");
    return Json(d);
  }

  std::string_view s_;
  size_t i_ = 0;
};

}  // namespace detail

inline Json::Json(const Json& o)
    : type_(o.type_), bool_(o.bool_), int_(o.int_), dbl_(o.dbl_), str_(o.str_),
      arr_(o.arr_ ? std::make_unique<Array>(*o.arr_) : nullptr),
      obj_(o.obj_ ? std::make_unique<Object>(*o.obj_) : nullptr) {}

inline Json::Json(Json&& o) noexcept = default;

inline Json& Json::operator=(const Json& o) {
  if (this != &o) {
    Json copy(o);
    *this = std::move(copy);
  }
  return *this;
}

inline Json& Json::operator=(Json&& o) noexcept = default;

inline Json::~Json() = default;

inline Json Json::array() {
  Json j;
  j.type_ = Type::Array;
  j.arr_ = std::make_unique<Array>();
  return j;
}

inline Json Json::array(std::initializer_list<Json> items) {
  Json j = array();
  for (const Json& v : items) j.arr_->push_back(v);
  return j;
}

inline Json Json::object() {
  Json j;
  j.type_ = Type::Object;
  j.obj_ = std::make_unique<Object>();
  return j;
}

inline Json Json::object(std::initializer_list<std::pair<std::string, Json>> members) {
  Json j = object();
  for (const auto& m : members) (*j.obj_)[m.first] = m.second;
  return j;
}

inline Json Json::parse(std::string_view text) { return detail::Parser(text).document(); }

inline std::string Json::str(std::string fallback) const {
  return type_ == Type::String ? str_ : fallback;
}

inline int64_t Json::integer(int64_t fallback) const {
  switch (type_) {
    case Type::Int: return int_;
    case Type::Double: return static_cast<int64_t>(dbl_);
    case Type::String: {
      char* end = nullptr;
      long long v = std::strtoll(str_.c_str(), &end, 10);
      return (!str_.empty() && *end == '\0') ? static_cast<int64_t>(v) : fallback;
    }
    default: return fallback;
  }
}

inline double Json::number(double fallback) const {
  switch (type_) {
    case Type::Int: return static_cast<double>(int_);
    case Type::Double: return dbl_;
    case Type::String: {
      char* end = nullptr;
      double v = std::strtod(str_.c_str(), &end);
      return (!str_.empty() && *end == '\0') ? v : fallback;
    }
    default: return fallback;
  }
}

inline bool Json::boolean(bool fallback) const { return type_ == Type::Bool ? bool_ : fallback; }

inline size_t Json::size() const {
  if (type_ == Type::Array) return arr_->size();
  if (type_ == Type::Object) return obj_->size();
  return 0;
}

inline bool Json::contains(std::string_view key) const {
  return type_ == Type::Object && obj_->count(std::string(key)) > 0;
}

inline const Json& Json::operator[](std::string_view key) const {
  static const Json null_value;
  if (type_ != Type::Object) return null_value;
  auto it = obj_->find(std::string(key));
  return it == obj_->end() ? null_value : it->second;
}

inline const Json& Json::operator[](size_t index) const {
  static const Json null_value;
  if (type_ != Type::Array || index >= arr_->size()) return null_value;
  return (*arr_)[index];
}

inline Json& Json::set(std::string_view key, Json v) {
  if (type_ == Type::Null) *this = object();
  if (type_ != Type::Object) throw JsonError("not an object");
  (*obj_)[std::string(key)] = std::move(v);
  return *this;
}

inline void Json::push_back(Json v) {
  if (type_ == Type::Null) *this = array();
  if (type_ != Type::Array) throw JsonError("not an array");
  arr_->push_back(std::move(v));
}

inline const Json::Array& Json::elements() const {
  if (type_ != Type::Array) throw JsonError("not an array");
  return *arr_;
}

inline const Json::Object& Json::items() const {
  if (type_ != Type::Object) throw JsonError("not an object");
  return *obj_;
}

inline std::string Json::dump() const {
  std::string out;
  write(out);
  return out;
}

inline void Json::write(std::string& out) const {
  switch (type_) {
    case Type::Null: out += "null"; break;
    case Type::Bool: out += bool_ ? "true" : "false"; break;
    case Type::Int: out += std::to_string(int_); break;
    case Type::Double: {
      char buf[40];
      std::snprintf(buf, sizeof buf, "%.17g", dbl_);
      out += buf;
      break;
    }
    case Type::String: detail::quote(out, str_); break;
    case Type::Array: {
      out += '[';
      bool first = true;
      for (const Json& v : *arr_) {
        if (!first) out += ',';
        first = false;
        v.write(out);
      }
      out += ']';
      break;
    }
    case Type::Object: {
      out += '{';
      bool first = true;
      for (const auto& [k, v] : *obj_) {
        if (!first) out += ',';
        first = false;
        detail::quote(out, k);
        out += ':';
        v.write(out);
      }
      out += '}';
      break;
    }
  }
}

inline bool operator==(const Json& a, const Json& b) {
  if (a.type_ != b.type_) {
    if (a.is_number() && b.is_number()) return a.number() == b.number();
    return false;
  }
  switch (a.type_) {
    case Json::Type::Null: return true;
    case Json::Type::Bool: return a.bool_ == b.bool_;
    case Json::Type::Int: return a.int_ == b.int_;
    case Json::Type::Double: return a.dbl_ == b.dbl_;
    case Json::Type::String: return a.str_ == b.str_;
    case Json::Type::Array: return *a.arr_ == *b.arr_;
    case Json::Type::Object: return *a.obj_ == *b.obj_;
  }
  return false;
}

}  // namespace ferogram
