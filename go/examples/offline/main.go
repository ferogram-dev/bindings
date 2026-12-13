// Runs without a Telegram account. It shows the schema calls and the offline
// TL codec, which is a good first check that the native library loads.
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"

	ferogram "github.com/ferogram-dev/bindings/go"
)

func main() {
	ctx := context.Background()
	fmt.Println("ferogram-ffi", ferogram.Version(), "abi", ferogram.ABIVersion())

	c, err := ferogram.New(ferogram.Config{APIID: 12345, APIHash: "not-a-real-hash"})
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	info, err := c.TLInfo(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("schema: layer %d, %d functions, %d constructors, %d types\n",
		info.Layer, info.Functions, info.Constructors, info.Types)

	desc, err := c.TLDescribe(ctx, "messages.sendMessage")
	if err != nil {
		log.Fatal(err)
	}
	var d struct {
		Name    string `json:"name"`
		ID      string `json:"id"`
		Returns string `json:"returns"`
		Params  []struct {
			Name     string `json:"name"`
			Type     string `json:"type"`
			Optional bool   `json:"optional"`
		} `json:"params"`
	}
	if err := json.Unmarshal(desc, &d); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s (id %s) returns %s, %d params; required:", d.Name, d.ID, d.Returns, len(d.Params))
	for _, p := range d.Params {
		if !p.Optional && p.Type != "#" {
			fmt.Printf(" %s:%s", p.Name, p.Type)
		}
	}
	fmt.Println()

	// Serialize a function without a connection, the way you would before
	// handing bytes to Invoke.
	req, err := ferogram.TLEncode(ferogram.Object{
		"_":  "users.getUsers",
		"id": []any{"inputUserSelf"},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("users.getUsers([inputUserSelf]) =", hex.EncodeToString(req))

	// The generated wrappers need a connection, so this fails cleanly here.
	_, err = c.Messages.GetHistory(ctx, ferogram.MessagesGetHistoryParams{Peer: "me", Limit: 5})
	fmt.Println("messages.getHistory while offline:", err)
}
