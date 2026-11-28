package invite

import "testing"

func TestRoundTrip(t *testing.T) {
	in := Invite{Files: "https://files.example.com", User: "kaeporal", Pass: "p:a/s+s", Player: "Player 2"}
	line, err := in.Encode()
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode("Here is your invite:\r\n" + line + "\r\n")
	if err != nil || out != in {
		t.Fatalf("got %+v (%v)", out, err)
	}
	if !IsInvite(line) || IsInvite("hello") {
		t.Error("IsInvite")
	}
}

func TestRefuses(t *testing.T) {
	for _, bad := range []Invite{
		{Files: "http://files.example.com", User: "u", Pass: "p", Player: "x"},
		{Files: "https://u:p@files.example.com", User: "u", Pass: "p", Player: "x"},
		{Files: "https://files.example.com", User: "u", Pass: "", Player: "x"},
		{Files: "https://files.example.com", User: "u", Pass: "p"},
	} {
		if _, err := bad.Encode(); err == nil {
			t.Errorf("encoded %+v", bad)
		}
	}
	for _, text := range []string{"", "kaeporal-invite-v1:", "kaeporal-invite-v1:!!!", "kaeporal-invite-v1:e30"} {
		if _, err := Decode(text); err == nil {
			t.Errorf("decoded %q", text)
		}
	}
}
