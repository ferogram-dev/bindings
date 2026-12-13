package ferogram

import (
	"context"
	"encoding/json"
)

// Button is one inline keyboard button. Set Data for a callback button or URL for a link.
type Button struct {
	Text     string `json:"text"`
	Data     string `json:"data,omitempty"`
	URL      string `json:"url,omitempty"`
	WebApp   string `json:"web_app,omitempty"`   // URL of a web app to open
	CopyText string `json:"copy_text,omitempty"` // text copied to the clipboard
}

// SendOptions are the optional arguments shared by SendMessage, EditMessage and the reply helpers.
type SendOptions struct {
	ReplyTo   int32      `json:"reply_to,omitempty"`
	Silent    bool       `json:"silent,omitempty"`
	NoWebpage bool       `json:"no_webpage,omitempty"`
	NoForward bool       `json:"noforwards,omitempty"`
	ParseMode string     `json:"parse_mode,omitempty"` // "markdown" or "html"; needs the library's parsers feature
	Buttons   [][]Button `json:"buttons,omitempty"`
}

// withOptions merges opts over base and returns base.
func withOptions(base map[string]any, opts *SendOptions) (map[string]any, error) {
	if opts == nil {
		return base, nil
	}
	return mergeJSON(base, opts)
}

// mergeJSON writes the JSON fields of v into base.
func mergeJSON(base map[string]any, v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &base); err != nil {
		return nil, err
	}
	return base, nil
}

// SendMessage sends text. peer is "@name", "me", a numeric id, a phone number or a t.me link.
func (c *Client) SendMessage(ctx context.Context, peer any, text string, opts *SendOptions) (*Message, error) {
	args, err := withOptions(map[string]any{"peer": peer, "text": text}, opts)
	if err != nil {
		return nil, err
	}
	var m Message
	if err := c.CallInto(ctx, "send_message", args, &m); err != nil {
		return nil, err
	}
	m.client = c
	return &m, nil
}

func (c *Client) EditMessage(ctx context.Context, peer any, messageID int32, text string, opts *SendOptions) error {
	args, err := withOptions(map[string]any{"peer": peer, "message_id": messageID, "text": text}, opts)
	if err != nil {
		return err
	}
	return c.CallInto(ctx, "edit_message", args, nil)
}

// DeleteMessages removes messages. For channels peer is required.
func (c *Client) DeleteMessages(ctx context.Context, peer any, ids []int32, revoke bool) error {
	args := map[string]any{"ids": ids, "revoke": revoke}
	if peer != nil {
		args["peer"] = peer
	}
	return c.CallInto(ctx, "delete_messages", args, nil)
}

// AnswerCallback answers an inline button press. Empty text answers silently.
func (c *Client) AnswerCallback(ctx context.Context, queryID int64, text string, alert bool) error {
	args := map[string]any{"query_id": queryID}
	if text != "" {
		args["text"] = text
	}
	if alert {
		args["alert"] = true
	}
	return c.CallInto(ctx, "answer_callback", args, nil)
}

// FileOptions are the options of SendFile. Caption supports ParseMode like a message does.
type FileOptions struct {
	SendOptions
	Caption string `json:"caption,omitempty"`
	AsPhoto bool   `json:"as_photo,omitempty"` // send as a compressed photo instead of a document
}

// SendFile uploads the file at path and sends it.
func (c *Client) SendFile(ctx context.Context, peer any, path string, opts *FileOptions) (*Message, error) {
	args := map[string]any{"peer": peer, "path": path}
	if opts != nil {
		var err error
		if args, err = mergeJSON(args, opts); err != nil {
			return nil, err
		}
	}
	var m Message
	if err := c.CallInto(ctx, "send_file", args, &m); err != nil {
		return nil, err
	}
	m.client = c
	return &m, nil
}

// ForwardOptions are the options of ForwardMessages.
type ForwardOptions struct {
	Silent            bool  `json:"silent,omitempty"`
	DropAuthor        bool  `json:"drop_author,omitempty"`
	DropMediaCaptions bool  `json:"drop_media_captions,omitempty"`
	NoForwards        bool  `json:"noforwards,omitempty"`
	ReplyTo           int32 `json:"reply_to,omitempty"`
}

// ForwardMessages forwards messages with the given ids from one chat to another.
func (c *Client) ForwardMessages(ctx context.Context, to, from any, ids []int32, opts *ForwardOptions) ([]*Message, error) {
	args := map[string]any{"to": to, "from": from, "ids": ids}
	if opts != nil {
		var err error
		if args, err = mergeJSON(args, opts); err != nil {
			return nil, err
		}
	}
	var r struct {
		Messages []*Message `json:"messages"`
	}
	if err := c.CallInto(ctx, "forward_messages", args, &r); err != nil {
		return nil, err
	}
	return c.adopt(r.Messages), nil
}

// History is one page of a chat's messages, newest first.
type History struct {
	Messages       []*Message `json:"messages"`
	Count          int        `json:"count"`
	OffsetIDOffset int        `json:"offset_id_offset"`
}

// HistoryOptions page through a chat. OffsetID starts after that message id.
type HistoryOptions struct {
	OffsetID  int32 `json:"offset_id,omitempty"`
	AddOffset int32 `json:"add_offset,omitempty"`
}

// GetHistory returns up to limit messages of a chat.
func (c *Client) GetHistory(ctx context.Context, peer any, limit int32, opts *HistoryOptions) (*History, error) {
	args := map[string]any{"peer": peer, "limit": limit}
	if opts != nil {
		var err error
		if args, err = mergeJSON(args, opts); err != nil {
			return nil, err
		}
	}
	var h History
	if err := c.CallInto(ctx, "get_history", args, &h); err != nil {
		return nil, err
	}
	c.adopt(h.Messages)
	return &h, nil
}

// GetMessages fetches messages of a chat by id.
func (c *Client) GetMessages(ctx context.Context, peer any, ids []int32) ([]*Message, error) {
	var r struct {
		Messages []*Message `json:"messages"`
	}
	if err := c.CallInto(ctx, "get_messages", map[string]any{"peer": peer, "ids": ids}, &r); err != nil {
		return nil, err
	}
	return c.adopt(r.Messages), nil
}

func (c *Client) adopt(list []*Message) []*Message {
	for _, m := range list {
		m.client = c
	}
	return list
}

// ResolvedPeer is a peer looked up by name, id, phone or link. Input is the TL
// InputPeer object that raw calls need.
type ResolvedPeer struct {
	Kind  string `json:"kind"` // user, chat or channel
	ID    int64  `json:"id"`
	Input Object `json:"input"`
}

// ResolvePeer looks up a peer. peer is "@name", "me", a numeric id, a phone number or a t.me link.
func (c *Client) ResolvePeer(ctx context.Context, peer any) (*ResolvedPeer, error) {
	var r ResolvedPeer
	if err := c.CallInto(ctx, "resolve_peer", map[string]any{"peer": peer}, &r); err != nil {
		return nil, err
	}
	return &r, nil
}
