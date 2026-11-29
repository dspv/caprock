package mailstore

import (
	"context"
	"encoding/json"
	"strings"
)

// Unsubscribe is how to leave the mailing list a message came from, read
// from its List-Unsubscribe and List-Unsubscribe-Post headers (RFC 2369,
// RFC 8058). Nothing here is ever acted on without the user's click.
type Unsubscribe struct {
	// URL is the first https (or http) target: the sender's page, or with
	// OneClick the address the daemon POSTs to.
	URL string `json:"url,omitempty"`
	// OneClick: List-Unsubscribe-Post: List-Unsubscribe=One-Click and an
	// https URL, so one POST unsubscribes (RFC 8058).
	OneClick bool `json:"one_click,omitempty"`
	// Mailto is the first mailto: target's address, with the subject and
	// body it asks for.
	Mailto  string `json:"mailto,omitempty"`
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
	// Done is when the user unsubscribed from Caprock (unix seconds), and
	// How the way: one_click or mailto.
	Done int64  `json:"done,omitempty"`
	How  string `json:"how,omitempty"`
}

// Empty reports whether it names no way to unsubscribe.
func (u Unsubscribe) Empty() bool { return u.URL == "" && u.Mailto == "" }

// Encode is the stored form: "" for none.
func (u Unsubscribe) Encode() string {
	if u.Empty() {
		return ""
	}
	b, err := json.Marshal(u)
	if err != nil {
		return ""
	}
	return string(b)
}

// DecodeUnsubscribe reads the stored form; nil for none.
func DecodeUnsubscribe(s string) *Unsubscribe {
	if s == "" {
		return nil
	}
	var u Unsubscribe
	if json.Unmarshal([]byte(s), &u) != nil || u.Empty() {
		return nil
	}
	return &u
}

// SetUnsubscribe stores a message's unsubscribe facts ("" = none).
func (s *Store) SetUnsubscribe(ctx context.Context, id int64, enc string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET list_unsub=? WHERE id=?`, enc, id)
	return err
}

// SenderInbox lists the inbox messages of one account from one address,
// newest first, at most limit: what "archive the rest from this sender"
// after an unsubscribe would move.
func (s *Store) SenderInbox(ctx context.Context, accountID int64, addr string, limit int) ([]int64, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return []int64{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.id FROM messages m
		WHERE m.folder_id IN (SELECT id FROM folders WHERE account_id=? AND role='inbox')
		AND m.from_addr=? COLLATE NOCASE ORDER BY m.date DESC LIMIT ?`, accountID, addr, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
