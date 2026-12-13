// Echo and button bot.
//   FG_API_ID=12345 FG_API_HASH=abc FG_BOT_TOKEN=123:ABC ./ferogram_bot
#include <cstdlib>

#include "ferogram/ferogram.hpp"

using namespace ferogram;

int main() {
  ClientOptions o;
  o.api_id = std::atoi(std::getenv("FG_API_ID"));
  o.api_hash = std::getenv("FG_API_HASH");
  o.bot_token = std::getenv("FG_BOT_TOKEN");
  o.session = "bot.session";
  Client bot(o);

  bot.on_message({.command = "start"}, [](Message& m) {
    SendOptions opts;
    opts.buttons = {{Button::callback("Yes", "yes"), Button::callback("No", "no")}};
    m.reply("Pick one:", opts);
  });

  bot.on_callback_query([](CallbackQuery& q) {
    q.answer("You picked " + q.data());
    q.edit("You picked: " + q.data());
  });

  bot.on_message({.is_private = true}, [](Message& m) {
    if (!m.text().empty() && m.text()[0] != '/') m.reply(m.text());
  });

  bot.run();
}
