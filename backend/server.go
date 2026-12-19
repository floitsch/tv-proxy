package backend

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

func Start(ip string, index int, base, token, raw string, compat bool) (func(), int, error) {
	Log("Starting sharing: Wi-Fi IPv4=%t, compatibility=%t", ip != "" && index > 0, compat)
	u, e := url.Parse(base)
	if e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") || token == "" {
		return nil, 0, errors.New("Enter Jellyfin URL and API key")
	}
	host, e := netip.ParseAddr(u.Hostname())
	if e != nil || !host.Is4() {
		return nil, 0, errors.New("Use Jellyfin's IPv4 address")
	}
	local := net.ParseIP(ip).To4()
	if local == nil || local.IsUnspecified() || index <= 0 {
		return nil, 0, errors.New("Connect to Wi-Fi first")
	}
	t := &http.Transport{ResponseHeaderTimeout: 45 * time.Second, DisableCompression: true}
	closeVPN := func() {}
	if raw != "" {
		closeVPN, e = tunnel(t, raw, host)
		if e != nil {
			return nil, 0, e
		}
	}
	clean := func() { t.CloseIdleConnections(); closeVPN() }
	l := library{client: &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, base: strings.TrimRight(base, "/"), token: token, compat: compat}
	if e = l.load(); e != nil {
		clean()
		return nil, 0, e
	}
	Log("Library loaded: %d videos", len(l.paths))
	listener, e := net.Listen("tcp4", ip+":0")
	if e != nil {
		Log("HTTP listener failed: %s", failure(e))
		clean()
		return nil, 0, e
	}
	l.local = "http://" + listener.Addr().String()
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	rx, e := net.ListenMulticastUDP("udp4", &net.Interface{Index: index}, group)
	if e != nil {
		Log("SSDP multicast failed: %s", failure(e))
		listener.Close()
		clean()
		return nil, 0, e
	}
	tx, e := net.ListenUDP("udp4", &net.UDPAddr{IP: local})
	if e != nil {
		Log("SSDP sender failed: %s", failure(e))
		rx.Close()
		listener.Close()
		clean()
		return nil, 0, e
	}
	s := &http.Server{Handler: l.handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		if err := s.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			Log("HTTP server stopped: %s", failure(err))
		}
	}()
	Log("DLNA ready on Wi-Fi")
	done := make(chan struct{})
	go l.discover(rx, tx, group, done)
	return func() { close(done); rx.Close(); s.Close(); clean(); Log("Sharing stopped") }, len(l.paths), nil
}
func (l *library) discover(rx, tx *net.UDPConn, group *net.UDPAddr, done <-chan struct{}) {
	defer tx.Close()
	targets := []string{"upnp:rootdevice", uuid, media, directory, connection}
	send := func(dst *net.UDPAddr, st, state string) {
		for _, target := range targets {
			if st != "ssdp:all" && st != target {
				continue
			}
			usn := uuid
			if target != uuid {
				usn += "::" + target
			}
			first := "HTTP/1.1 200 OK\r\nEXT:\r\nST: " + target
			if state != "" {
				first = "NOTIFY * HTTP/1.1\r\nHOST: " + group.String() + "\r\nNTS: ssdp:" + state + "\r\nNT: " + target
			}
			msg := fmt.Sprintf("%s\r\nUSN: %s\r\nSERVER: %s\r\nCACHE-CONTROL: max-age=180\r\nLOCATION: %s/device.xml\r\n\r\n", first, usn, server, l.local)
			if _, err := tx.WriteToUDP([]byte(msg), dst); err != nil {
				Log("SSDP send failed: %s", failure(err))
				return
			}
		}
	}
	defer send(group, "ssdp:all", "byebye")
	buf := make([]byte, 8192)
	for {
		send(group, "ssdp:all", "alive")
		rx.SetReadDeadline(time.Now().Add(80 * time.Second))
		for {
			n, from, e := rx.ReadFromUDP(buf)
			if e != nil {
				if errors.Is(e, net.ErrClosed) {
					return
				}
				if ne, ok := e.(net.Error); ok && ne.Timeout() {
					break
				}
				Log("SSDP receiver stopped: %s", failure(e))
				return
			}
			select {
			case <-done:
				return
			default:
			}
			lines := strings.Split(string(buf[:n]), "\r\n")
			if lines[0] != "M-SEARCH * HTTP/1.1" {
				continue
			}
			for _, line := range lines {
				k, v, _ := strings.Cut(line, ":")
				if strings.EqualFold(k, "ST") {
					Log("SSDP search received")
					send(from, strings.TrimSpace(v), "")
					break
				}
			}
		}
	}
}
