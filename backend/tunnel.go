package backend

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// Convert a single-peer wg-quick profile to WireGuard's userspace API.
// Only the Jellyfin host needs a route in this private stack.
func profile(raw string, host netip.Addr) (netip.Addr, string, error) {
	var addr netip.Addr
	var private, public, psk, endpoint, section string
	var allowed bool
	bad := func(reason string) (netip.Addr, string, error) { return netip.Addr{}, "", errors.New(reason) }
	for _, line := range strings.Split(raw, "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line == "[Interface]" || line == "[Peer]" {
			if section == "[Peer]" {
				return bad("Use a single WireGuard peer")
			}
			section = line
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return bad("Invalid WireGuard profile")
		}
		value = strings.TrimSpace(value)
		field := section + strings.TrimSpace(key)
		switch field {
		case "[Interface]Address":
			for _, v := range strings.Split(value, ",") {
				ip, _, _ := strings.Cut(strings.TrimSpace(v), "/")
				if a, e := netip.ParseAddr(ip); e == nil && a.Is4() {
					addr = a
				}
			}
		case "[Interface]PrivateKey", "[Peer]PublicKey", "[Peer]PresharedKey":
			b, e := base64.StdEncoding.DecodeString(value)
			if e != nil || len(b) != 32 {
				return bad("Invalid WireGuard key")
			}
			*map[string]*string{"[Interface]PrivateKey": &private, "[Peer]PublicKey": &public, "[Peer]PresharedKey": &psk}[field] = fmt.Sprintf("%x", b)
		case "[Peer]Endpoint":
			endpoint = value
		case "[Peer]AllowedIPs":
			for _, v := range strings.Split(value, ",") {
				p, e := netip.ParsePrefix(strings.TrimSpace(v))
				if e == nil && p.Contains(host) {
					allowed = true
				}
			}
		}
	}
	if !addr.IsValid() || private == "" || public == "" || endpoint == "" {
		return bad("Missing WireGuard IPv4 address, key or endpoint")
	}
	if !allowed {
		return bad("Jellyfin address outside AllowedIPs")
	}
	ep, e := net.ResolveUDPAddr("udp", endpoint)
	if e != nil || ep.IP == nil || ep.Port == 0 {
		return bad("Cannot resolve WireGuard endpoint")
	}
	cfg := "private_key=" + private + "\npublic_key=" + public + "\n"
	if psk != "" {
		cfg += "preshared_key=" + psk + "\n"
	}
	return addr, cfg + "endpoint=" + ep.String() + "\nallowed_ip=" + host.String() + "/32\npersistent_keepalive_interval=25\n", nil
}
