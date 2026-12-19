package backend

import (
	"fmt"
	"sort"
	"strings"
)

type video struct {
	ID, Name, Container, Type        string
	SeriesID, SeriesName, SeasonName string
	ParentIndexNumber, IndexNumber   int
	RunTimeTicks, Size               int64
	MediaSources                     []struct {
		Size, RunTimeTicks int64
		Container          string
	}
}

type node struct {
	id, parent, title string
	order             int
	children          []*node
	item              *video
}

func (l *library) folder(parent *node, id, title string, order int) *node {
	if n := l.nodes[id]; n != nil {
		return n
	}
	n := &node{id: id, parent: "-1", title: title, order: order}
	if parent != nil {
		n.parent = parent.id
		parent.children = append(parent.children, n)
	}
	l.nodes[id] = n
	return n
}

func (l *library) initCatalog() {
	l.nodes = map[string]*node{}
	l.paths = map[string]string{}
	root := l.folder(nil, "0", "TV Proxy", 0)
	l.folder(root, "movies", "Movies", 0)
	l.folder(root, "shows", "TV Shows", 1)
}

func (l *library) add(m video) {
	if !safeID.MatchString(m.ID) || l.nodes[m.ID] != nil {
		return
	}
	parent := l.nodes["movies"]
	title := m.Name
	if m.Type == "Episode" {
		seriesID := m.SeriesID
		if !safeID.MatchString(seriesID) {
			seriesID = fmt.Sprintf("%x", m.SeriesName)
		}
		seriesName := m.SeriesName
		if seriesName == "" {
			seriesName = "Unknown series"
		}
		series := l.folder(l.nodes["shows"], "show-"+seriesID, seriesName, 0)
		season := m.SeasonName
		if season == "" {
			season = fmt.Sprintf("Season %d", m.ParentIndexNumber)
		}
		parent = l.folder(series, fmt.Sprintf("%s-%d", series.id, m.ParentIndexNumber), season, m.ParentIndexNumber)
		title = fmt.Sprintf("S%02dE%02d · %s", m.ParentIndexNumber, m.IndexNumber, m.Name)
	}
	if len(m.MediaSources) > 0 {
		src := m.MediaSources[0]
		if src.Size > 0 {
			m.Size = src.Size
		}
		if m.RunTimeTicks == 0 {
			m.RunTimeTicks = src.RunTimeTicks
		}
		if src.Container != "" {
			m.Container = src.Container
		}
		m.MediaSources = nil
	}
	m.Container = strings.ToLower(strings.Split(m.Container, ",")[0])
	if !safeExt.MatchString(m.Container) {
		m.Container = "bin"
	}
	if l.compat {
		m.Container = "ts"
	}
	n := l.folder(parent, m.ID, title, m.IndexNumber)
	n.item = &m
	l.paths[m.path()] = m.ID
}

func (l *library) sortShows() {
	for _, n := range l.nodes {
		if n.id == "shows" || strings.HasPrefix(n.id, "show-") {
			sort.SliceStable(n.children, func(i, j int) bool {
				a, b := n.children[i], n.children[j]
				if a.order != b.order {
					return a.order < b.order
				}
				return a.title < b.title
			})
		}
	}
}

func (l *library) features() string {
	// OP=01 advertises byte ranges only. Live transcoding has no stable byte offsets.
	if l.compat {
		return "DLNA.ORG_OP=00;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000"
	}
	return "DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"
}

func (m video) attributes(compat bool) string {
	var a string
	if !compat && m.Size > 0 {
		a = fmt.Sprintf(` size="%d"`, m.Size)
	}
	if ms := m.RunTimeTicks / 10000; ms > 0 {
		a += fmt.Sprintf(` duration="%d:%02d:%02d.%03d"`, ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
	}
	return a
}
