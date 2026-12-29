package studio

// Local addition (distributed-agent): AX_STUDIO_GRAFANA names a Grafana whose
// dashboards Studio shows in a frame: one for the machines on the Cluster
// page, one for each task on its Metrics tab.

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
)

const (
	// defaultMachinesDashboard and defaultTaskDashboard are the UIDs of the
	// dashboards Studio frames unless the environment names others.
	defaultMachinesDashboard = "ax-machines"
	defaultTaskDashboard     = "ax-task"
)

// Grafana is where the framed dashboards are.
type Grafana struct {
	// URL is Grafana's address without a trailing slash.
	URL string `json:"url"`
	// Machines and Task are dashboard UIDs.
	Machines string `json:"machines"`
	Task     string `json:"task"`
	// origin is the scheme and host the page may put in a frame.
	origin string
}

var dashboardUID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// grafanaFromEnv reads AX_STUDIO_GRAFANA and the two optional dashboard UIDs
// (AX_STUDIO_GRAFANA_MACHINES, AX_STUDIO_GRAFANA_TASK). It returns nil when no
// Grafana is named.
func grafanaFromEnv() (*Grafana, error) {
	raw := strings.TrimSpace(os.Getenv("AX_STUDIO_GRAFANA"))
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("AX_STUDIO_GRAFANA %q is not an address: %w", raw, err)
	}
	// The address goes into the page's Content-Security-Policy, so it must be
	// a plain web address and nothing more.
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return nil, fmt.Errorf("AX_STUDIO_GRAFANA %q must start with http:// or https://", raw)
	case u.Host == "" || u.Hostname() == "":
		return nil, fmt.Errorf("AX_STUDIO_GRAFANA %q has no host", raw)
	case u.User != nil:
		return nil, fmt.Errorf("AX_STUDIO_GRAFANA must not hold a user name or password")
	case u.RawQuery != "" || u.Fragment != "":
		return nil, fmt.Errorf("AX_STUDIO_GRAFANA %q must not hold a query or a fragment", raw)
	case strings.ContainsAny(u.Host+u.Path, " ;,'\"*"):
		return nil, fmt.Errorf("AX_STUDIO_GRAFANA %q has characters an address can't have", raw)
	}
	g := &Grafana{
		URL:      u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"),
		Machines: defaultMachinesDashboard,
		Task:     defaultTaskDashboard,
		origin:   u.Scheme + "://" + u.Host,
	}
	for name, into := range map[string]*string{"AX_STUDIO_GRAFANA_MACHINES": &g.Machines, "AX_STUDIO_GRAFANA_TASK": &g.Task} {
		v := strings.TrimSpace(os.Getenv(name))
		if v == "" {
			continue
		}
		if !dashboardUID.MatchString(v) {
			return nil, fmt.Errorf("%s %q is not a dashboard UID (letters, digits, - and _)", name, v)
		}
		*into = v
	}
	return g, nil
}

// frameSource is what the Content-Security-Policy lets the page frame.
func (g *Grafana) frameSource() string {
	if g == nil {
		return "'none'"
	}
	return g.origin
}
