package glance

import (
	"context"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

var tailscaleWidgetTemplate = mustParseTemplate("tailscale.html", "widget-base.html")

type tailscaleWidget struct {
	widgetBase    `yaml:",inline"`
	SocketPath    string            `yaml:"socket-path"`
	HideShared    bool              `yaml:"hide-shared"`
	CollapseAfter int               `yaml:"collapse-after"`
	Devices       []tailscaleDevice `yaml:"-"`
	OnlineCount   int               `yaml:"-"`
}

type tailscaleDevice struct {
	Name       string
	OS         string
	IP         string
	Online     bool
	IsSelf     bool
	IsShared   bool
	IsExitNode bool
	Owner      string
	LastSeen   time.Time
}

func (widget *tailscaleWidget) initialize() error {
	widget.withTitle("Tailscale").withCacheDuration(time.Minute)

	if widget.SocketPath == "" {
		widget.SocketPath = "/var/run/tailscale/tailscaled.sock"
	}

	if widget.CollapseAfter == 0 || widget.CollapseAfter < -1 {
		widget.CollapseAfter = 6
	}

	return nil
}

func (widget *tailscaleWidget) update(ctx context.Context) {
	devices, err := fetchTailscaleDevices(widget.SocketPath, widget.HideShared)

	if !widget.canContinueUpdateAfterHandlingErr(err) {
		return
	}

	widget.OnlineCount = 0
	for i := range devices {
		if devices[i].Online {
			widget.OnlineCount++
		}
	}

	widget.Devices = devices
}

func (widget *tailscaleWidget) Render() template.HTML {
	return widget.renderTemplate(widget, tailscaleWidgetTemplate)
}

type tailscaleStatusResponseJson struct {
	Self *tailscalePeerJson            `json:"Self"`
	Peer map[string]*tailscalePeerJson `json:"Peer"`
	User map[string]struct {
		LoginName string `json:"LoginName"`
	} `json:"User"`
}

type tailscalePeerJson struct {
	HostName     string    `json:"HostName"`
	DNSName      string    `json:"DNSName"`
	OS           string    `json:"OS"`
	Online       bool      `json:"Online"`
	ExitNode     bool      `json:"ExitNode"`
	LastSeen     time.Time `json:"LastSeen"`
	TailscaleIPs []string  `json:"TailscaleIPs"`
	UserID       int64     `json:"UserID"`
}

// Reads device status from tailscaled's local API, the same source `tailscale status` uses
func fetchTailscaleDevices(socketPath string, hideShared bool) ([]tailscaleDevice, error) {
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// The host name is required by tailscaled but otherwise meaningless over a unix socket
	request, err := http.NewRequestWithContext(ctx, "GET", "http://local-tailscaled.sock/localapi/v0/status", nil)
	if err != nil {
		return nil, err
	}

	status, err := decodeJsonFromRequest[tailscaleStatusResponseJson](client, request)
	if err != nil {
		return nil, fmt.Errorf("%w: could not read tailscale status: %v", errNoContent, err)
	}

	if status.Self == nil {
		return nil, fmt.Errorf("%w: tailscale is not logged in", errNoContent)
	}

	toDevice := func(peer *tailscalePeerJson, isSelf bool) tailscaleDevice {
		device := tailscaleDevice{
			Name:       peer.HostName,
			OS:         peer.OS,
			Online:     peer.Online || isSelf,
			IsSelf:     isSelf,
			IsShared:   peer.UserID != status.Self.UserID,
			IsExitNode: peer.ExitNode,
			LastSeen:   peer.LastSeen,
		}

		// Phones report "localhost" as their host name, the MagicDNS name is more useful
		if label, _, _ := strings.Cut(peer.DNSName, "."); label != "" {
			device.Name = label
		}

		if len(peer.TailscaleIPs) > 0 {
			device.IP = peer.TailscaleIPs[0]
		}

		if device.IsShared {
			if user, ok := status.User[fmt.Sprint(peer.UserID)]; ok {
				device.Owner, _, _ = strings.Cut(user.LoginName, "@")
			}
		}

		return device
	}

	devices := []tailscaleDevice{toDevice(status.Self, true)}

	for _, peer := range status.Peer {
		device := toDevice(peer, false)
		if hideShared && device.IsShared {
			continue
		}

		devices = append(devices, device)
	}

	sort.SliceStable(devices, func(i, j int) bool {
		a, b := devices[i], devices[j]
		if a.IsSelf != b.IsSelf {
			return a.IsSelf
		}
		if a.Online != b.Online {
			return a.Online
		}
		if a.IsShared != b.IsShared {
			return !a.IsShared
		}
		return a.Name < b.Name
	})

	return devices, nil
}
