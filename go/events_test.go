package ferogram

import "testing"

func TestMatchCommand(t *testing.T) {
	cases := []struct {
		text, name string
		want       bool
	}{
		{"/start", "start", true},
		{"/start hello", "start", true},
		{"/start@my_bot hello", "start", true},
		{"/START", "start", true},
		{"/starting", "start", false},
		{"start", "start", false},
		{"hi /start", "start", false},
		{"", "start", false},
	}
	for _, c := range cases {
		if got := matchCommand(c.text, c.name); got != c.want {
			t.Errorf("matchCommand(%q, %q) = %v, want %v", c.text, c.name, got, c.want)
		}
	}
}

func TestParseMessageUpdate(t *testing.T) {
	raw := `{"type":"new_message","id":7,"chat_id":-1001234567890,"chat_type":"channel",` +
		`"sender_id":null,"text":"/start hi","date":1700000000,"outgoing":false,"raw":{"_":"message"}}`
	u, err := parseUpdate([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := u.Message()
	if !ok {
		t.Fatal("not a message")
	}
	if m.ID != 7 || m.ChatID != -1001234567890 || m.SenderID != 0 || m.Text != "/start hi" || m.Outgoing {
		t.Fatalf("bad message: %+v", m)
	}
	if _, ok := u.CallbackQuery(); ok {
		t.Fatal("message parsed as callback")
	}
}

func TestParseCallbackUpdate(t *testing.T) {
	raw := `{"type":"callback_query","query_id":55,"user_id":9,"chat_id":9,"message_id":3,` +
		`"data":{"base64":"eWVz","text":"yes"}}`
	u, err := parseUpdate([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	q, ok := u.CallbackQuery()
	if !ok || q.QueryID != 55 || q.Data() != "yes" {
		t.Fatalf("bad callback: %+v ok=%v", q, ok)
	}
	nonText := &CallbackQuery{RawData: &BinaryData{Base64: "/w=="}}
	if nonText.Data() != "\xff" {
		t.Fatalf("binary data decoded wrong: %q", nonText.Data())
	}
}
