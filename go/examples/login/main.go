// Logs a user account in from the terminal, prints a few facts, and calls the
// generated API with bare-string constructor names.
//
//	API_ID=12345 API_HASH=... go run ./examples/login +15551234567
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	ferogram "github.com/ferogram-dev/bindings/go"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: login <phone>")
	}
	apiID, err := strconv.Atoi(os.Getenv("API_ID"))
	if err != nil {
		log.Fatal("set API_ID")
	}
	ctx := context.Background()

	c, err := ferogram.New(ferogram.Config{
		APIID:       int32(apiID),
		APIHash:     os.Getenv("API_HASH"),
		SessionPath: "user.session",
	})
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	// Start asks on the terminal for the code and, if needed, the 2FA password.
	phone := os.Args[1]
	me, err := c.Start(ctx, ferogram.StartOptions{
		Phone: func(context.Context) (string, error) { return phone, nil },
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("logged in as %s %s (id %d)\n", me.FirstName, me.LastName, me.ID)

	users, err := c.Users.GetUsers(ctx, ferogram.UsersGetUsersParams{ID: []any{"inputUserSelf"}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("users.getUsers returned", len(users), "user")

	dialogs, err := c.Messages.GetDialogs(ctx, ferogram.MessagesGetDialogsParams{
		OffsetPeer: "inputPeerEmpty",
		Limit:      5,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("dialogs reply type:", dialogs["_"])
}
