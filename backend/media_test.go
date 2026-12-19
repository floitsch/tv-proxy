package backend

import (
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func TestProxy(t *testing.T) {
	for _, compat := range []bool{false, true} {
		l := library{base: "http://10.0.0.1:8096", local: "http://192.168.1.2:3000", token: "secret", compat: compat}
		l.client = &http.Client{Transport: roundTrip(func(r *http.Request) *http.Response {
			if r.Header.Get("Authorization") != `MediaBrowser Client="TV Proxy", Device="Android", DeviceId="org.loitsch.tvproxy", Version="0.1", Token="secret"` || r.Header.Get("X-Emby-Token") != "" {
				t.Fatal("missing token")
			}
			res := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("movie"))}
			if r.URL.Path == "/Items" {
				res.Body = io.NopCloser(strings.NewReader(`{"Items":[{"Id":"aa","Name":"First","Container":"mp4"},{"Id":"bb","Name":"A & B","Container":"mkv"}]}`))
			} else if compat {
				if r.URL.Path != "/Videos/bb/stream.ts" || r.URL.Query().Get("MaxHeight") != "720" || r.Header.Get("Range") != "" {
					t.Fatal(r.URL)
				}
			} else {
				if r.URL.Path != "/Videos/bb/stream" || r.Header.Get("Range") != "bytes=2-6" {
					t.Fatal(r.URL)
				}
				res.StatusCode = 206
				res.Header.Set("Content-Range", "bytes 2-6/7")
				res.Header.Set("Set-Cookie", "secret")
			}
			return res
		})}
		if e := l.load(); e != nil {
			t.Fatal(e)
		}
		h := l.handler()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/control/ContentDirectory", strings.NewReader(`<Envelope><Body><Browse><ObjectID>movies</ObjectID><StartingIndex>1</StartingIndex><RequestedCount>1</RequestedCount></Browse></Body></Envelope>`)))
		var soap struct {
			Result string `xml:"Body>BrowseResponse>Result"`
		}
		var items struct {
			Items []struct {
				URL   string `xml:"res"`
				Title string `xml:"title"`
			} `xml:"item"`
		}
		if xml.Unmarshal(w.Body.Bytes(), &soap) != nil || xml.Unmarshal([]byte(soap.Result), &items) != nil || len(items.Items) != 1 || items.Items[0].Title != "A & B" || !strings.HasPrefix(items.Items[0].URL, l.local+"/movie/bb.") || strings.Contains(soap.Result, "secret") {
			t.Fatal(w.Body.String())
		}
		req := httptest.NewRequest("GET", items.Items[0].URL, nil)
		req.Header.Set("Range", "bytes=2-6")
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Body.String() != "movie" || w.Header().Get("Set-Cookie") != "" || !compat && (w.Code != 206 || w.Header().Get("Content-Range") != "bytes 2-6/7") {
			t.Fatal(w)
		}
	}
}
func TestProfile(t *testing.T) {
	const raw = `[Interface]
Address=10.10.1.2/32
PrivateKey=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=
[Peer]
PublicKey=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=
Endpoint=192.0.2.1:51820
AllowedIPs=10.0.0.0/8`
	addr, cfg, e := profile(raw, netip.MustParseAddr("10.0.0.5"))
	if e != nil || addr.String() != "10.10.1.2" || !strings.Contains(cfg, "allowed_ip=10.0.0.5/32") {
		t.Fatal(e)
	}
	if _, _, e = profile(raw, netip.MustParseAddr("192.168.1.1")); e == nil {
		t.Fatal("accepted excluded route")
	}
}

func TestUnauthorizedLibrary(t *testing.T) {
	l := library{
		base: "http://192.0.2.1:8096", token: "private-token",
		client: &http.Client{Transport: roundTrip(func(*http.Request) *http.Response {
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}
		})},
	}
	err := l.load()
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), l.token) {
		t.Fatalf("unexpected authentication error: %v", err)
	}
}

func TestEpisodesAndSeekMetadata(t *testing.T) {
	l := library{}
	l.initCatalog()
	for _, m := range []video{
		{ID: "ab", IndexNumber: 10, ParentIndexNumber: 2},
		{ID: "ac", IndexNumber: 2, ParentIndexNumber: 2, Size: 5000000000, RunTimeTicks: 37234560000},
		{ID: "ad", IndexNumber: 1, ParentIndexNumber: 1},
	} {
		m.Type = "Episode"
		m.SeriesID = "cc"
		m.SeriesName = "A & B"
		m.Container = "mp4"
		l.add(m)
	}
	l.sortShows()
	if l.nodes["show-cc"].children[0].order != 1 || l.nodes["show-cc-2"].children[0].id != "ac" {
		t.Fatal("wrong season or episode ordering")
	}
	for _, compat := range []bool{false, true} {
		l.compat = compat
		got := l.browse(browse{ObjectID: "show-cc-2", RequestedCount: 1})
		if !strings.Contains(got, "1:02:03.456") || !strings.Contains(got, "S02E02") || !strings.Contains(got, "<TotalMatches>2</TotalMatches>") || strings.Contains(got, "5000000000") == compat || strings.Contains(got, "DLNA.ORG_OP=01") == compat {
			t.Fatal(got)
		}
	}
}
