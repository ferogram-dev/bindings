import { Client } from '../src';

async function main() {
  const app = new Client({
    apiId: Number(process.env.FG_API_ID),
    apiHash: process.env.FG_API_HASH!,
    session: 'me.session',
  });
  try {
    const me = await app.start(); // asks for phone, code and 2FA password
    console.log('signed in as', me.first_name);
    await app.sendMessage('me', 'hello from ferogram');
    for (const m of await app.getHistory('me', 3)) console.log(m.id, m.text);
    console.log(await app.messages.getHistory({ peer: 'me', limit: 1 }));
  } finally {
    app.close();
  }
}

main();
