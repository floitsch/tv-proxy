//go:build !offline

package backend

import (
	"errors"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"net/http"
	"net/netip"
)

func tunnel(t *http.Transport, raw string, host netip.Addr) (func(), error) {
	addr, cfg, e := profile(raw, host)
	if e != nil {
		return nil, e
	}
	tun, stack, e := netstack.CreateNetTUN([]netip.Addr{addr}, nil, 1280)
	if e != nil {
		return nil, e
	}
	dev := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	if dev.IpcSet(cfg) != nil || dev.Up() != nil {
		dev.Close()
		return nil, errors.New("WireGuard setup failed")
	}
	t.DialContext = stack.DialContext
	return dev.Close, nil
}
