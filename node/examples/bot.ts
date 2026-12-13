import { Button, Client } from '../src';

const bot = new Client({
  apiId: Number(process.env.FG_API_ID),
  apiHash: process.env.FG_API_HASH!,
  botToken: process.env.FG_BOT_TOKEN,
  session: 'bot.session',
});

bot.onMessage({ command: 'start' }, (msg) =>
  msg.reply('Pick one:', { buttons: [[Button.callback('Yes', 'yes'), Button.callback('No', 'no')]] }),
);

bot.onCallbackQuery(async (q) => {
  await q.answer(`You picked ${q.data}`);
  await q.edit(`You picked: ${q.data}`);
});

bot.onMessage({ private: true }, (msg) => {
  if (!msg.text.startsWith('/')) return msg.reply(msg.text);
});

bot.run();
