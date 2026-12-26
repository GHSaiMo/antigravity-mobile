package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
)

const (
	pktTypeHubProbe      = "mgy_hub_probe"
	pktTypeHubAnnounce   = "mgy_hub_announce"
	pktTypeNodeAnnounce  = "mgy_node_announce"
	maxHubDiscoveredCap  = 256
	discoveredStaleAfter = 5 * time.Minute
)

// DiscoveryPacket is the compact JSON UDP datagram exchanged on the LAN discovery port.
// Secrets are NEVER transmitted in plaintext; only a non-reversible ClusterHash is included.
type DiscoveryPacket struct {
	Type        string `json:"type"`
	NodeID      string `json:"node_id,omitempty"`
	HubID       string `json:"hub_id,omitempty"`
	Name        string `json:"name,omitempty"`
	OS          string `json:"os,omitempty"`
	Mode        string `json:"mode,omitempty"` // "standalone" | "node"
	Port        int    `json:"port,omitempty"`
	Version     string `json:"version,omitempty"`
	LSHealthy   bool   `json:"ls_healthy,omitempty"`
	ClusterHash string `json:"cluster_hash,omitempty"`
	HubURL      string `json:"hub_url,omitempty"`
	TS          int64  `json:"ts,omitempty"`
}

// ParseDiscoveryPacket decodes and validates a UDP LAN discovery packet.
func ParseDiscoveryPacket(raw []byte) (DiscoveryPacket, bool) {
	if len(raw) == 0 || len(raw) > 2048 {
		return DiscoveryPacket{}, false
	}
	var pkt DiscoveryPacket
	if err := json.Unmarshal(raw, &pkt); err != nil {
		return DiscoveryPacket{}, false
	}
	switch pkt.Type {
	case pktTypeHubProbe, pktTypeHubAnnounce, pktTypeNodeAnnounce:
		return pkt, true
	default:
		return DiscoveryPacket{}, false
	}
}

// lanBroadcastAddrs enumerates IPv4 subnet directed broadcast addresses plus 255.255.255.255.
func lanBroadcastAddrs(port int) []*net.UDPAddr {
	seen := make(map[string]struct{})
	var out []*net.UDPAddr
	add := func(ip net.IP) {
		v4 := ip.To4()
		if v4 == nil {
			return
		}
		key := v4.String()
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, &net.UDPAddr{IP: v4, Port: port})
	}

	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				ipNet, ok := addr.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipNet.IP.To4()
				if ip4 == nil || len(ipNet.Mask) != 4 {
					continue
				}
				bcast := make(net.IP, 4)
				for i := 0; i < 4; i++ {
					bcast[i] = ip4[i] | ^ipNet.Mask[i]
				}
				add(bcast)
			}
		}
	}
	add(net.IPv4bcast)
	return out
}

// startHubDiscovery runs the Hub's UDP listener and periodic + on-demand LAN discovery probes.
func (h *Hub) startHubDiscovery(ctx context.Context) {
	if h.opts.DisableDiscovery {
		return
	}
	port := h.opts.DiscoveryPort
	if port <= 0 {
		port = DefaultDiscoveryPort
	}

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: port})
	listeningOnDiscoveryPort := err == nil
	if err != nil {
		// Fall back to an ephemeral UDP socket if another local mgy instance owns the discovery port,
		// so active probes can still reach both LAN peers and same-host listeners on `port`.
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			slog.Warn("[Hub] LAN UDP discovery listener unavailable (static nodes & POST /api/v1/hub/register still work)",
				"port", port, "err", err)
			return
		}
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	sendProbe := func() {
		pkt := DiscoveryPacket{
			Type:   pktTypeHubProbe,
			HubID:  h.hubID,
			Name:   h.hubName,
			OS:     runtime.GOOS,
			HubURL: h.opts.AdvertiseURL,
			TS:     time.Now().Unix(),
		}
		data, err := json.Marshal(pkt)
		if err != nil {
			return
		}
		for _, target := range lanBroadcastAddrs(port) {
			_, _ = conn.WriteToUDP(data, target)
		}
		if !listeningOnDiscoveryPort {
			_, _ = conn.WriteToUDP(data, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		}
	}

	// Periodic + on-demand probe broadcaster
	go func() {
		sendProbe()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-h.probeTrigger:
				sendProbe()
			case <-ticker.C:
				sendProbe()
			}
		}
	}()

	// Receive loop
	go func() {
		buf := make([]byte, 2048)
		for {
			n, remote, err := conn.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			pkt, ok := ParseDiscoveryPacket(buf[:n])
			if !ok {
				continue
			}
			h.handleDiscoveryPacket(pkt, remote)
		}
	}()
}

func (h *Hub) triggerDiscoveryProbe() {
	if h == nil || h.opts.DisableDiscovery || h.probeTrigger == nil {
		return
	}
	select {
	case h.probeTrigger <- struct{}{}:
	default:
	}
}

func isPrivateOrLoopbackIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	s := ip.String()
	return auth.IsLoopbackAddr(s) || auth.IsPrivateLANAddr(s)
}

func isPrivateOrLoopbackUDPAddr(remote *net.UDPAddr) bool {
	if remote == nil || remote.IP == nil {
		return false
	}
	return isPrivateOrLoopbackIP(remote.IP)
}

func shouldRespondToDiscoveryProbe(pkt DiscoveryPacket, remote *net.UDPAddr) bool {
	if pkt.Type != pktTypeHubProbe && pkt.Type != pktTypeHubAnnounce {
		return false
	}
	return isPrivateOrLoopbackUDPAddr(remote)
}

func (h *Hub) handleDiscoveryPacket(pkt DiscoveryPacket, remote *net.UDPAddr) {
	if pkt.Type != pktTypeNodeAnnounce || !isPrivateOrLoopbackUDPAddr(remote) {
		return
	}
	if pkt.Port <= 0 || pkt.Port > 65535 {
		return
	}
	nodeID := SanitizeNodeID(pkt.NodeID)
	if isReservedBuiltInNodeID(nodeID) || nodeID == h.hubID || h.isVirtualNode(nodeID) {
		return
	}
	ip := remote.IP.To4()
	if ip == nil {
		return
	}
	// Never discover ourselves on loopback when running a non-headless Hub.
	if !h.opts.Headless && h.opts.LocalPort > 0 && ip.IsLoopback() && pkt.Port == h.opts.LocalPort {
		return
	}

	baseURL := fmt.Sprintf("http://%s:%d", ip.String(), pkt.Port)
	name := strings.TrimSpace(pkt.Name)
	if name == "" {
		name = nodeID
	}
	mode := strings.TrimSpace(pkt.Mode)
	if mode == "" {
		mode = "node"
	}

	// UDP LAN discovery is strictly informational (pending candidate list only); NEVER auto-join
	// or overwrite an existing node's BaseURL based on unauthenticated UDP packets or ClusterHash.
	now := time.Now()
	h.discMu.Lock()
	if h.discovered == nil {
		h.discovered = make(map[string]DiscoveredNode)
	}
	h.discovered[nodeID] = DiscoveredNode{
		NodeID:           nodeID,
		Name:             name,
		OS:               pkt.OS,
		Mode:             mode,
		BaseURL:          baseURL,
		Port:             pkt.Port,
		Version:          pkt.Version,
		LSHealthy:        pkt.LSHealthy,
		HasSecretMatch:   false,
		RequiresPairCode: true,
		LastSeen:         now,
	}
	if len(h.discovered) > maxHubDiscoveredCap {
		for id, entry := range h.discovered {
			if now.Sub(entry.LastSeen) > discoveredStaleAfter {
				delete(h.discovered, id)
			}
		}
		if len(h.discovered) > maxHubDiscoveredCap {
			type discAge struct {
				id       string
				lastSeen time.Time
			}
			items := make([]discAge, 0, len(h.discovered))
			for id, entry := range h.discovered {
				items = append(items, discAge{id: id, lastSeen: entry.LastSeen})
			}
			sort.Slice(items, func(i, j int) bool {
				return items[i].lastSeen.Before(items[j].lastSeen)
			})
			evict := len(items) - maxHubDiscoveredCap
			if minDrop := maxHubDiscoveredCap / 10; minDrop > evict {
				evict = minDrop
			}
			if evict > len(items) {
				evict = len(items)
			}
			for i := 0; i < evict; i++ {
				delete(h.discovered, items[i].id)
			}
		}
	}
	h.discMu.Unlock()

	// If an already-paired node (e.g. a standalone mgy bound via confirmation code) moved to a new DHCP IP,
	// verify its identity via HMAC-SHA256 challenge-response before updating BaseURL — never send nodeToken to unverified IPs!
	if existing, exists := h.store.GetNode(nodeID); exists && existing.Enabled && existing.Token != "" && existing.BaseURL != baseURL {
		go h.verifyAndMigrateNodeIP(existing, baseURL, name)
	}
}

// NodeAnnouncerConfig configures UDP discovery announcement/response for a LAN mgy gateway.
type NodeAnnouncerConfig struct {
	NodeID        string
	NodeName      string
	Mode          string // "standalone" | "node"
	HTTPPort      int
	Version       string
	DiscoveryPort int
	ClusterSecret string
	PassiveOnly   bool // when true (standalone mgy), only reply to Hub probes; never broadcast unsolicited
	IsLSHealthy   func() bool
	OnHubFound    func(hubURL, hubName string)
}

// StartNodeDiscoveryResponder listens for LAN Hub probes and (unless PassiveOnly) periodically advertises this node.
func StartNodeDiscoveryResponder(ctx context.Context, cfg NodeAnnouncerConfig) {
	port := cfg.DiscoveryPort
	if port <= 0 {
		port = DefaultDiscoveryPort
	}
	if cfg.HTTPPort <= 0 {
		return
	}

	// Bind on the discovery port if available; if another local instance already owns the port,
	// fall back to an ephemeral UDP socket (for active node announcements).
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: port})
	listeningOnDiscoveryPort := err == nil
	if err != nil {
		if cfg.PassiveOnly {
			slog.Debug("[HubNode] Passive LAN discovery skipped (UDP port already in use)", "port", port, "err", err)
			return
		}
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			slog.Warn("[HubNode] UDP discovery unavailable", "err", err)
			return
		}
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	mode := strings.TrimSpace(cfg.Mode)
	if mode == "" {
		if cfg.PassiveOnly {
			mode = "standalone"
		} else {
			mode = "node"
		}
	}

	buildPacket := func() []byte {
		healthy := false
		if cfg.IsLSHealthy != nil {
			healthy = cfg.IsLSHealthy()
		}
		pkt := DiscoveryPacket{
			Type:      pktTypeNodeAnnounce,
			NodeID:    cfg.NodeID,
			Name:      cfg.NodeName,
			OS:        runtime.GOOS,
			Mode:      mode,
			Port:      cfg.HTTPPort,
			Version:   cfg.Version,
			LSHealthy: healthy,
			TS:        time.Now().Unix(),
		}
		data, _ := json.Marshal(pkt)
		return data
	}

	if !cfg.PassiveOnly {
		broadcast := func() {
			data := buildPacket()
			if len(data) == 0 {
				return
			}
			for _, target := range lanBroadcastAddrs(port) {
				_, _ = conn.WriteToUDP(data, target)
			}
			if !listeningOnDiscoveryPort {
				// Same-host Hub fallback
				_, _ = conn.WriteToUDP(data, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
			}
		}

		// Periodic announcer for dedicated `mgy node` mode
		go func() {
			broadcast()
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					broadcast()
				}
			}
		}()
	}

	// Probe listener (shared by passive standalone mgy and active mgy node)
	go func() {
		buf := make([]byte, 2048)
		for {
			n, remote, err := conn.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			pkt, ok := ParseDiscoveryPacket(buf[:n])
			if !ok {
				continue
			}
			if shouldRespondToDiscoveryProbe(pkt, remote) {
				if data := buildPacket(); len(data) > 0 {
					_, _ = conn.WriteToUDP(data, remote)
				}
				if !cfg.PassiveOnly && cfg.OnHubFound != nil && pkt.HubURL != "" {
					normURL := NormalizeBaseURL(pkt.HubURL)
					if normURL != "" && hubURLMatchesUDPSource(normURL, remote.IP) {
						cfg.OnHubFound(normURL, pkt.Name)
					}
				}
			}
		}
	}()
}

// hubURLMatchesUDPSource ensures a UDP-advertised HubURL points to the exact LAN IP that sent the
// UDP datagram, blocking third-party UDP spoofing/SSRF redirects to unrelated hosts.
func hubURLMatchesUDPSource(hubURL string, sourceIP net.IP) bool {
	if !isPrivateOrLoopbackIP(sourceIP) {
		return false
	}
	u, err := url.Parse(hubURL)
	if err != nil {
		return false
	}
	host := strings.Trim(strings.TrimSpace(u.Hostname()), "[]")
	parsed := net.ParseIP(host)
	if parsed == nil {
		return false
	}
	return parsed.Equal(sourceIP)
}
