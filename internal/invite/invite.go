// Package invite encodes what a player needs to reach the host: the files URL, its credentials and their slot name.
package invite

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const prefix = "kaeporal-invite-v1:"

// Invite is one player's way in.
type Invite struct {
	Files  string `json:"files"`
	User   string `json:"user"`
	Pass   string `json:"pass"`
	Player string `json:"player"`
}

// Encode returns the invite as one line of text.
func (i Invite) Encode() (string, error) {
	if err := i.check(); err != nil {
		return "", err
	}
	b, err := json.Marshal(i)
	if err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// Decode reads an invite from text holding one (a file's content or a pasted line).
func Decode(text string) (Invite, error) {
	var i Invite
	at := strings.Index(text, prefix)
	if at < 0 {
		return i, errors.New("no kaeporal invite in this text")
	}
	rest := strings.Fields(text[at+len(prefix):])
	if len(rest) == 0 {
		return i, errors.New("empty invite")
	}
	b, err := base64.RawURLEncoding.DecodeString(rest[0])
	if err != nil {
		return i, errors.New("damaged invite")
	}
	if err := json.Unmarshal(b, &i); err != nil {
		return i, errors.New("damaged invite")
	}
	return i, i.check()
}

// IsInvite says whether text holds an invite.
func IsInvite(text string) bool { return strings.Contains(text, prefix) }

func (i Invite) check() error {
	u, err := url.Parse(i.Files)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("invite: files must be an https URL without credentials")
	}
	if i.User == "" || i.Pass == "" || i.Player == "" {
		return errors.New("invite: user, pass and player are required")
	}
	return nil
}
