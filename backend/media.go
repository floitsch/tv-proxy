package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type library struct {
	client             *http.Client
	base, token, local string
	compat             bool
	nodes              map[string]*node
	paths              map[string]string
}

func (l *library) request(ctx context.Context, method, path, span string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, method, l.base+path, nil)
	if e != nil {
		return nil, e
	}
	// Jellyfin 12 disables legacy X-Emby-Token authentication by default.
	if strings.ContainsAny(l.token, "\r\n\"\\,") {
		return nil, fmt.Errorf("invalid API key format")
	}
	r.Header.Set("Authorization", `MediaBrowser Client="TV Proxy", Device="Android", DeviceId="org.loitsch.tvproxy", Version="0.1", Token="`+l.token+`"`)
	if span != "" {
		r.Header.Set("Range", span)
	}
	operation := "library"
	if strings.HasPrefix(path, "/Videos/") {
		operation = "stream"
	}
	start := time.Now()
	res, err := l.client.Do(r)
	if err != nil {
		Log("Jellyfin %s failed after %d ms: %s", operation, time.Since(start).Milliseconds(), failure(err))
	} else {
		Log("Jellyfin %s HTTP %d in %d ms", operation, res.StatusCode, time.Since(start).Milliseconds())
	}
	return res, err
}

var safeID = regexp.MustCompile("^[a-fA-F0-9-]+$")
var safeExt = regexp.MustCompile("^[a-z0-9]{1,10}$")

func (l *library) load() error {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	l.initCatalog()
	for offset := 0; ; {
		path := fmt.Sprintf("/Items?Recursive=true&IncludeItemTypes=Movie,Episode&Fields=MediaSources&SortBy=SortName&SortOrder=Ascending&Limit=200&StartIndex=%d", offset)
		res, e := l.request(ctx, "GET", path, "")
		if e != nil {
			return fmt.Errorf("Cannot reach Jellyfin. Check address and VPN")
		}
		if res.StatusCode != 200 {
			res.Body.Close()
		}
		if res.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("Jellyfin rejected the API key (401). Check the key in the Jellyfin dashboard")
		}
		if res.StatusCode != 200 {
			return fmt.Errorf("Jellyfin returned HTTP %d", res.StatusCode)
		}
		var result struct {
			Items            []video
			TotalRecordCount int
		}
		err := json.NewDecoder(res.Body).Decode(&result)
		res.Body.Close()
		if err != nil {
			return fmt.Errorf("Invalid Jellyfin library response")
		}
		for _, m := range result.Items {
			l.add(m)
		}
		offset += len(result.Items)
		if len(result.Items) == 0 || offset >= result.TotalRecordCount {
			break
		}
	}
	l.sortShows()
	return nil
}
func (m video) path() string { return "/movie/" + m.ID + "." + m.Container }
func (m video) mime() string {
	if v := map[string]string{"mkv": "video/x-matroska", "ts": "video/mp2t", "avi": "video/x-msvideo", "m4v": "video/mp4", "mpg": "video/mpeg"}[m.Container]; v != "" {
		return v
	}
	return "video/" + m.Container
}

func (l *library) stream(w http.ResponseWriter, r *http.Request) {
	id, ok := l.paths[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	span := r.Header.Get("Range")
	Log("Playback request: HEAD=%t, range=%t, time seek=%t", r.Method == http.MethodHead, span != "", r.Header.Get("TimeSeekRange.dlna.org") != "")
	path := "/Videos/" + id + "/stream?Static=true"
	if l.compat {
		span = ""
		path = "/Videos/" + id + "/stream.ts?Static=false&VideoCodec=h264&AudioCodec=aac&MaxWidth=1280&MaxHeight=720&VideoBitRate=4000000&AudioBitRate=160000&MaxAudioChannels=2&AllowVideoStreamCopy=false&AllowAudioStreamCopy=false"
	}
	res, e := l.request(r.Context(), r.Method, path, span)
	if e != nil {
		w.WriteHeader(502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 416 {
		w.Header().Set("Content-Range", res.Header.Get("Content-Range"))
		w.WriteHeader(416)
		return
	}
	if res.StatusCode != 200 && res.StatusCode != 206 {
		w.WriteHeader(502)
		return
	}
	for _, k := range []string{"Content-Type", "Content-Length", "Accept-Ranges", "Content-Range", "Last-Modified", "ETag"} {
		if v := res.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	if l.compat {
		w.Header().Set("Content-Type", "video/mp2t")
		w.Header().Del("Accept-Ranges")
	}
	w.Header().Set("transferMode.dlna.org", "Streaming")
	w.Header().Set("contentFeatures.dlna.org", l.features())
	w.WriteHeader(res.StatusCode)
	start := time.Now()
	n, err := io.Copy(w, res.Body)
	if err != nil {
		Log("Stream interrupted after %d bytes in %d ms: %s", n, time.Since(start).Milliseconds(), failure(err))
		panic(http.ErrAbortHandler)
	}
	if r.Method != http.MethodHead {
		Log("Stream completed: %d bytes in %d ms", n, time.Since(start).Milliseconds())
	}
}
