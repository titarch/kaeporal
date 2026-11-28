// Package roomurl normalizes an Archipelago room address for zootr-nx.
package roomurl

import (
	"fmt"
	"net"
	"net/url"
)

// Normalize returns room as wss://host:port. archipelago_rs (zootr's client) takes a missing port as 38281, not 443,
// so a wss:// address behind a reverse proxy needs its :443 written out.
func Normalize(room string) (string, error) {
	u, err := url.Parse(room)
	if err != nil || u.Scheme != "wss" || u.Hostname() == "" || u.User != nil {
		return "", fmt.Errorf("room %q: want wss://host[:port]", room)
	}
	if u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), "443")
	}
	return u.String(), nil
}
