// User account: logs in on the terminal, then sends and reads messages.
//   FG_API_ID=12345 FG_API_HASH=abc ./ferogram_user
#include <cstdlib>
#include <iostream>

#include "ferogram/api.hpp"

using namespace ferogram;

int main() {
  ClientOptions o;
  o.api_id = std::atoi(std::getenv("FG_API_ID"));
  o.api_hash = std::getenv("FG_API_HASH");
  o.session = "me.session";
  Client app(o);

  Json me = app.start();  // asks for phone, code and 2FA password
  std::cout << "signed in as " << me["first_name"].str() << "\n";

  app.send_message("me", "hello from ferogram");
  for (const Message& m : app.get_history("me", 3)) std::cout << m.id() << " " << m.text() << "\n";

  // Every Telegram function, with typed parameters:
  api::Api api(app);
  std::cout << api.messages.get_history({.peer = "me", .limit = 1}).dump() << "\n";
}
