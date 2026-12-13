// A small bot: /start greets with a button, /history counts messages using a
// generated call, anything else is echoed back.
//
//	API_ID=12345 API_HASH=... BOT_TOKEN=123:ABC go run ./examples/echobot
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"

	ferogram "github.com/ferogram-dev/bindings/go"
)

func main() {
	apiID, err := strconv.Atoi(os.Getenv("API_ID"))
	if err != nil {
		log.Fatal("set API_ID")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	bot, err := ferogram.New(ferogram.Config{
		APIID:       int32(apiID),
		APIHash:     os.Getenv("API_HASH"),
		SessionPath: "echobot.session",
	})
	if err != nil {
		log.Fatal(err)
	}
	defer bot.Close()

	me, err := bot.Start(ctx, ferogram.StartOptions{BotToken: os.Getenv("BOT_TOKEN")})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("running as @%s", me.Username)

	bot.OnCommand("start", func(ctx context.Context, m *ferogram.Message) {
		m.Reply(ctx, "hello", &ferogram.SendOptions{
			Buttons: [][]ferogram.Button{{{Text: "Press me", Data: "pressed"}}},
		})
	})

	bot.OnCommand("history", func(ctx context.Context, m *ferogram.Message) {
		res, err := bot.Messages.GetHistory(ctx, ferogram.MessagesGetHistoryParams{Peer: m.ChatID, Limit: 1})
		if err != nil {
			m.Reply(ctx, "failed: "+err.Error(), nil)
			return
		}
		// A small chat answers with messages.messages, which has the list. A
		// larger one answers with messages.messagesSlice, which has a count.
		if n, ok := res["count"].(float64); ok {
			m.Reply(ctx, fmt.Sprintf("about %d messages in this chat", int(n)), nil)
			return
		}
		list, _ := res["messages"].([]any)
		m.Reply(ctx, fmt.Sprintf("%d messages in this chat", len(list)), nil)
	})

	bot.OnMessage(func(ctx context.Context, m *ferogram.Message) {
		if m.Text != "" && m.Text[0] != '/' {
			m.Reply(ctx, m.Text, nil)
		}
	}, ferogram.Incoming(), ferogram.Private())

	bot.OnCallback(func(ctx context.Context, q *ferogram.CallbackQuery) {
		q.Answer(ctx, "you pressed "+q.Data(), false)
	})

	if err := bot.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
