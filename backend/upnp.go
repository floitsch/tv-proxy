package backend

import (
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
)

const uuid = "uuid:68c70d7a-3819-4563-9210-1c510dcf6831"
const server = "Android/16 UPnP/1.0 TVProxy/1.0"
const media = "urn:schemas-upnp-org:device:MediaServer:1"
const directory = "urn:schemas-upnp-org:service:ContentDirectory:1"
const connection = "urn:schemas-upnp-org:service:ConnectionManager:1"

func deviceXML() string {
	services := ""
	for _, name := range []string{"ContentDirectory", "ConnectionManager"} {
		services += fmt.Sprintf(`<service><serviceType>urn:schemas-upnp-org:service:%[1]s:1</serviceType><serviceId>urn:upnp-org:serviceId:%[1]s</serviceId><SCPDURL>/%[1]s.xml</SCPDURL><controlURL>/control/%[1]s</controlURL><eventSubURL>/events/%[1]s</eventSubURL></service>`, name)
	}
	return `<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><device><deviceType>` + media + `</deviceType><friendlyName>TV Proxy</friendlyName><manufacturer>Florian Loitsch</manufacturer><modelName>TV Proxy</modelName><UDN>` + uuid + `</UDN><serviceList>` + services + `</serviceList></device></root>`
}

type action struct{ name, in, out string }

func description(actions ...action) string {
	var list, vars strings.Builder
	seen := map[string]bool{}
	for _, a := range actions {
		fmt.Fprintf(&list, "<action><name>%s</name><argumentList>", a.name)
		for i, args := range []string{a.in, a.out} {
			for _, arg := range strings.Fields(args) {
				fmt.Fprintf(&list, "<argument><name>%s</name><direction>%s</direction><relatedStateVariable>A_ARG_TYPE_%s</relatedStateVariable></argument>", arg, []string{"in", "out"}[i], arg)
				if !seen[arg] {
					typ := "string"
					switch arg {
					case "StartingIndex", "RequestedCount", "NumberReturned", "TotalMatches", "UpdateID", "Id":
						typ = "ui4"
					}
					fmt.Fprintf(&vars, `<stateVariable sendEvents="no"><name>A_ARG_TYPE_%s</name><dataType>%s</dataType></stateVariable>`, arg, typ)
					seen[arg] = true
				}
			}
		}
		list.WriteString("</argumentList></action>")
	}
	return `<scpd xmlns="urn:schemas-upnp-org:service-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><actionList>` + list.String() + "</actionList><serviceStateTable>" + vars.String() + "</serviceStateTable></scpd>"
}

type browse struct {
	ObjectID, BrowseFlag          string
	StartingIndex, RequestedCount uint32
}

func (l *library) browse(b browse) string {
	var d strings.Builder
	d.WriteString(`<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/">`)
	var entries []*node
	if n := l.nodes[b.ObjectID]; n != nil {
		entries = n.children
		if b.BrowseFlag == "BrowseMetadata" {
			entries = []*node{n}
		}
	}
	total := len(entries)
	start := min(int(b.StartingIndex), total)
	end := total
	if b.RequestedCount != 0 {
		end = min(end, start+int(b.RequestedCount))
	}
	count := end - start
	Log("DLNA browse: returned %d of %d entries", count, total)
	for _, n := range entries[start:end] {
		title := html.EscapeString(n.title)
		if n.item == nil {
			fmt.Fprintf(&d, `<container id="%s" parentID="%s" restricted="1" childCount="%d"><dc:title>%s</dc:title><upnp:class>object.container</upnp:class></container>`, n.id, n.parent, len(n.children), title)
			continue
		}
		m := n.item
		class := "object.item.videoItem.movie"
		if m.Type == "Episode" {
			class = "object.item.videoItem"
		}
		fmt.Fprintf(&d, `<item id="%s" parentID="%s" restricted="1"><dc:title>%s</dc:title><upnp:class>%s</upnp:class><res protocolInfo="http-get:*:%s:%s"%s>%s%s</res></item>`, n.id, n.parent, title, class, m.mime(), l.features(), m.attributes(l.compat), l.local, m.path())
	}
	d.WriteString("</DIDL-Lite>")
	return fmt.Sprintf("<Result>%s</Result><NumberReturned>%d</NumberReturned><TotalMatches>%d</TotalMatches><UpdateID>1</UpdateID>", html.EscapeString(d.String()), count, total)
}

func (l *library) control(w http.ResponseWriter, r *http.Request) {
	var envelope struct {
		Body struct {
			Action struct {
				XMLName xml.Name
				browse
			} `xml:",any"`
		}
	}
	if xml.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&envelope) != nil {
		w.WriteHeader(400)
		return
	}
	a := envelope.Body.Action
	ns, result := directory, ""
	switch a.XMLName.Local {
	case "Browse":
		result = l.browse(a.browse)
	case "GetSystemUpdateID":
		result = "<Id>1</Id>"
	case "GetSearchCapabilities":
		result = "<SearchCaps/>"
	case "GetSortCapabilities":
		result = "<SortCaps/>"
	case "GetProtocolInfo":
		ns = connection
		result = "<Source>http-get:*:video/*:*</Source><Sink/>"
	case "GetCurrentConnectionIDs":
		ns = connection
		result = "<ConnectionIDs>0</ConnectionIDs>"
	default:
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%[1]sResponse xmlns:u="%[2]s">%[3]s</u:%[1]sResponse></s:Body></s:Envelope>`, a.XMLName.Local, ns, result)
}

func (l *library) handler() http.Handler {
	mux := http.NewServeMux()
	for path, body := range map[string]string{
		"/device.xml":            deviceXML(),
		"/ContentDirectory.xml":  description(action{"Browse", "ObjectID BrowseFlag Filter StartingIndex RequestedCount SortCriteria", "Result NumberReturned TotalMatches UpdateID"}, action{"GetSystemUpdateID", "", "Id"}, action{"GetSearchCapabilities", "", "SearchCaps"}, action{"GetSortCapabilities", "", "SortCaps"}),
		"/ConnectionManager.xml": description(action{"GetProtocolInfo", "", "Source Sink"}, action{"GetCurrentConnectionIDs", "", "ConnectionIDs"}),
	} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			if path == "/device.xml" {
				Log("DLNA device description requested")
			}
			io.WriteString(w, body)
		})
	}
	mux.HandleFunc("POST /control/", l.control)
	mux.HandleFunc("GET /movie/", l.stream)
	return mux
}
