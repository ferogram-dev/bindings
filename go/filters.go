package ferogram

import "regexp"

// Filter decides whether a handler sees a message. Pass filters to OnMessage,
// OnCommand and OnEdited; a message must pass all of them.
type Filter func(*Message) bool

// Incoming drops the account's own outgoing messages.
func Incoming() Filter { return func(m *Message) bool { return !m.Outgoing } }

// Private keeps messages from one-to-one chats.
func Private() Filter { return func(m *Message) bool { return m.ChatType == "private" } }

// Group keeps messages from basic groups and supergroups.
func Group() Filter { return func(m *Message) bool { return m.ChatType == "group" } }

// Channel keeps messages from channels.
func Channel() Filter { return func(m *Message) bool { return m.ChatType == "channel" } }

// Pattern keeps messages whose text matches re.
func Pattern(re *regexp.Regexp) Filter {
	return func(m *Message) bool { return re.MatchString(m.Text) }
}

// From keeps messages sent by one of the given user ids.
func From(ids ...int64) Filter {
	return func(m *Message) bool {
		for _, id := range ids {
			if m.SenderID == id {
				return true
			}
		}
		return false
	}
}

// Not inverts a filter.
func Not(f Filter) Filter { return func(m *Message) bool { return !f(m) } }

func passes(filters []Filter, m *Message) bool {
	for _, f := range filters {
		if !f(m) {
			return false
		}
	}
	return true
}
