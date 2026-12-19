//go:build offline

package backend

import (
	"errors"
	"net/http"
	"net/netip"
)

func tunnel(*http.Transport, string, netip.Addr) (func(), error) {
	return nil, errors.New("This offline build requires an external VPN. Clear the imported profile to continue.")
}
