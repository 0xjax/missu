package syncdata

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	// MDNSServiceType 是 Missu 局域网同步的标准 DNS-SD 服务类型（兼容 Android NsdManager）。
	MDNSServiceType = "_missu-sync._tcp.local."
	mdnsMulticastIP = "224.0.0.251"
	mdnsPort        = 5353

	dnsTypeA    = 1
	dnsTypePTR  = 12
	dnsTypeTXT  = 16
	dnsTypeSRV  = 33
	dnsTypeANY  = 255
	dnsClassIN  = 1
	dnsFlushBit = 0x8000
)

// mdnsResponder 是零第三方依赖的极简 RFC 6762/6763 mDNS 服务广播器，
// 用于在标准 224.0.0.251:5353 通道向 Android NsdManager 公布 Missu 桌面端同步宿主。
type mdnsResponder struct {
	instanceFQDN string
	hostFQDN     string
	port         uint16
	txtRecords   []string
	ipv4s        []net.IP

	mu      sync.Mutex
	conns   []*net.UDPConn
	stopCh  chan struct{}
	stopped bool
}

func startMDNSResponder(instanceName, hostID, fingerprint string, port int) (*mdnsResponder, error) {
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid mdns port: %d", port)
	}
	cleanName := sanitizeMDNSLabel(instanceName)
	if cleanName == "" {
		cleanName = "Missu-Desktop"
	}
	shortID := sanitizeMDNSLabel(hostID)
	if shortID == "" {
		shortID = "missu"
	}
	hostFQDN := fmt.Sprintf("missu-%s.local.", shortID)
	instanceFQDN := fmt.Sprintf("%s.%s", cleanName, MDNSServiceType)

	ipv4s := collectLocalIPv4s()
	if len(ipv4s) == 0 {
		return nil, fmt.Errorf("no active local IPv4 interface for mdns")
	}

	txts := []string{
		"v=2",
		"dev=windows",
		"name=" + truncateUTF8(strings.TrimSpace(instanceName), 48),
	}
	if strings.TrimSpace(hostID) != "" {
		txts = append(txts, "id="+strings.TrimSpace(hostID))
	}
	if len(fingerprint) >= 16 {
		txts = append(txts, "fp="+strings.ToLower(strings.TrimSpace(fingerprint)))
	}

	mcastAddr := &net.UDPAddr{IP: net.ParseIP(mdnsMulticastIP), Port: mdnsPort}
	var conns []*net.UDPConn

	// 优先为每个支持多播的活动网卡加入 224.0.0.251:5353，确保手机热点与 Wi-Fi 接口都能收到查询。
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		if !ifaceHasUsableIPv4(iface) {
			continue
		}
		if c, err := net.ListenMulticastUDP("udp4", &iface, mcastAddr); err == nil {
			conns = append(conns, c)
		}
	}
	if len(conns) == 0 {
		if c, err := net.ListenMulticastUDP("udp4", nil, mcastAddr); err == nil {
			conns = append(conns, c)
		}
	}
	if len(conns) == 0 {
		// 若 5353 被占用无法监听，仍保留一个普通 UDP 套接字用于主动发送公告。
		if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0}); err == nil {
			conns = append(conns, c)
		}
	}
	if len(conns) == 0 {
		return nil, fmt.Errorf("failed to open any mdns udp socket")
	}

	r := &mdnsResponder{
		instanceFQDN: instanceFQDN,
		hostFQDN:     hostFQDN,
		port:         uint16(port),
		txtRecords:   txts,
		ipv4s:        ipv4s,
		conns:        conns,
		stopCh:       make(chan struct{}),
	}

	// 启动后立即发 2 次公告，随后周期性小频次刷新，配合查询即时应答。
	r.announce(120)
	go r.announceLoop()
	for _, c := range conns {
		go r.serveConn(c, mcastAddr)
	}
	return r, nil
}

func (r *mdnsResponder) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	r.stopped = true
	close(r.stopCh)
	conns := r.conns
	r.conns = nil
	r.mu.Unlock()

	// 发送 TTL=0 Goodbye 报文，让 Android NsdManager 立即感知设备下线。
	pkt := r.buildResponsePacket(0)
	mcastAddr := &net.UDPAddr{IP: net.ParseIP(mdnsMulticastIP), Port: mdnsPort}
	for _, c := range conns {
		_, _ = c.WriteToUDP(pkt, mcastAddr)
		_ = c.Close()
	}
}

func (r *mdnsResponder) announce(ttl uint32) {
	pkt := r.buildResponsePacket(ttl)
	mcastAddr := &net.UDPAddr{IP: net.ParseIP(mdnsMulticastIP), Port: mdnsPort}
	r.mu.Lock()
	conns := append([]*net.UDPConn(nil), r.conns...)
	r.mu.Unlock()
	for _, c := range conns {
		_, _ = c.WriteToUDP(pkt, mcastAddr)
	}
}

func (r *mdnsResponder) announceLoop() {
	t1 := time.NewTimer(1 * time.Second)
	defer t1.Stop()
	select {
	case <-r.stopCh:
		return
	case <-t1.C:
		r.announce(120)
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			r.announce(120)
		}
	}
}

func (r *mdnsResponder) serveConn(conn *net.UDPConn, mcastAddr *net.UDPAddr) {
	buf := make([]byte, 4096)
	for {
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n < 12 {
			continue
		}
		flags := binary.BigEndian.Uint16(buf[2:4])
		if flags&0x8000 != 0 {
			// 忽略响应包，仅处理查询包（QR == 0）
			continue
		}
		qdCount := int(binary.BigEndian.Uint16(buf[4:6]))
		if qdCount <= 0 {
			continue
		}
		if !r.matchesAnyQuestion(buf[:n], qdCount) {
			continue
		}
		pkt := r.buildResponsePacket(120)
		_, _ = conn.WriteToUDP(pkt, mcastAddr)
		if remote != nil && remote.Port != mdnsPort {
			// 兼容单播响应请求（QU 标志或非 5353 源端口）
			_, _ = conn.WriteToUDP(pkt, remote)
		}
	}
}

func (r *mdnsResponder) matchesAnyQuestion(msg []byte, qdCount int) bool {
	off := 12
	wantService := strings.ToLower(MDNSServiceType)
	wantInstance := strings.ToLower(r.instanceFQDN)
	wantHost := strings.ToLower(r.hostFQDN)
	for i := 0; i < qdCount && off < len(msg); i++ {
		name, nextOff, ok := decodeDNSName(msg, off)
		if !ok || nextOff+4 > len(msg) {
			return false
		}
		qtype := binary.BigEndian.Uint16(msg[nextOff : nextOff+2])
		off = nextOff + 4

		lower := strings.ToLower(name)
		if lower == wantService && (qtype == dnsTypePTR || qtype == dnsTypeANY) {
			return true
		}
		if lower == wantInstance && (qtype == dnsTypeSRV || qtype == dnsTypeTXT || qtype == dnsTypeANY) {
			return true
		}
		if lower == wantHost && (qtype == dnsTypeA || qtype == dnsTypeANY) {
			return true
		}
		if lower == "_services._dns-sd._udp.local." && (qtype == dnsTypePTR || qtype == dnsTypeANY) {
			return true
		}
	}
	return false
}

func (r *mdnsResponder) buildResponsePacket(ttl uint32) []byte {
	var answers [][]byte

	// 1. PTR: _missu-sync._tcp.local. -> <instance>._missu-sync._tcp.local.
	answers = append(answers, buildDNSRecord(MDNSServiceType, dnsTypePTR, dnsClassIN, ttl, encodeDNSName(r.instanceFQDN)))

	// 2. SRV: <instance>._missu-sync._tcp.local. -> (0, 0, port, hostFQDN)
	var srvData []byte
	srvHeader := make([]byte, 6)
	binary.BigEndian.PutUint16(srvHeader[4:6], r.port)
	srvData = append(srvData, srvHeader...)
	srvData = append(srvData, encodeDNSName(r.hostFQDN)...)
	answers = append(answers, buildDNSRecord(r.instanceFQDN, dnsTypeSRV, dnsClassIN|dnsFlushBit, ttl, srvData))

	// 3. TXT: <instance>._missu-sync._tcp.local. -> kv pairs
	var txtData []byte
	for _, entry := range r.txtRecords {
		b := []byte(entry)
		if len(b) == 0 || len(b) > 255 {
			continue
		}
		txtData = append(txtData, byte(len(b)))
		txtData = append(txtData, b...)
	}
	if len(txtData) == 0 {
		txtData = []byte{0}
	}
	answers = append(answers, buildDNSRecord(r.instanceFQDN, dnsTypeTXT, dnsClassIN|dnsFlushBit, ttl, txtData))

	// 4. A records for hostFQDN
	for _, ip := range r.ipv4s {
		v4 := ip.To4()
		if v4 == nil {
			continue
		}
		answers = append(answers, buildDNSRecord(r.hostFQDN, dnsTypeA, dnsClassIN|dnsFlushBit, ttl, v4))
	}

	header := make([]byte, 12)
	binary.BigEndian.PutUint16(header[2:4], 0x8400) // QR=1, AA=1
	binary.BigEndian.PutUint16(header[6:8], uint16(len(answers)))

	out := make([]byte, 0, 512)
	out = append(out, header...)
	for _, rec := range answers {
		out = append(out, rec...)
	}
	return out
}

func buildDNSRecord(name string, rtype, class uint16, ttl uint32, rdata []byte) []byte {
	encoded := encodeDNSName(name)
	out := make([]byte, len(encoded)+10+len(rdata))
	copy(out, encoded)
	off := len(encoded)
	binary.BigEndian.PutUint16(out[off:off+2], rtype)
	binary.BigEndian.PutUint16(out[off+2:off+4], class)
	binary.BigEndian.PutUint32(out[off+4:off+8], ttl)
	binary.BigEndian.PutUint16(out[off+8:off+10], uint16(len(rdata)))
	copy(out[off+10:], rdata)
	return out
}

func encodeDNSName(name string) []byte {
	trimmed := strings.Trim(name, ".")
	if trimmed == "" {
		return []byte{0}
	}
	labels := strings.Split(trimmed, ".")
	out := make([]byte, 0, len(trimmed)+2)
	for _, lbl := range labels {
		if len(lbl) == 0 {
			continue
		}
		if len(lbl) > 63 {
			lbl = lbl[:63]
		}
		out = append(out, byte(len(lbl)))
		out = append(out, lbl...)
	}
	out = append(out, 0)
	return out
}

func decodeDNSName(msg []byte, start int) (string, int, bool) {
	var labels []string
	off := start
	jumped := false
	endOff := start
	for hops := 0; hops < 64 && off < len(msg); hops++ {
		l := int(msg[off])
		if l == 0 {
			if !jumped {
				endOff = off + 1
			}
			return strings.Join(labels, ".") + ".", endOff, true
		}
		if l&0xC0 == 0xC0 {
			if off+1 >= len(msg) {
				return "", 0, false
			}
			ptr := int(binary.BigEndian.Uint16(msg[off:off+2]) & 0x3FFF)
			if !jumped {
				endOff = off + 2
				jumped = true
			}
			off = ptr
			continue
		}
		off++
		if off+l > len(msg) {
			return "", 0, false
		}
		labels = append(labels, string(msg[off:off+l]))
		off += l
	}
	return "", 0, false
}

func sanitizeMDNSLabel(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
		if b.Len() >= 32 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	out := ""
	for _, r := range s {
		if len(out)+len(string(r)) > maxBytes {
			break
		}
		out += string(r)
	}
	return out
}

func ifaceHasUsableIPv4(iface net.Interface) bool {
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipNet, ok := a.(*net.IPNet); ok {
			if v4 := ipNet.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
				return true
			}
		}
	}
	return false
}

func collectLocalIPv4s() []net.IP {
	rawAddrs := collectLocalIPv4Addresses(1)
	out := make([]net.IP, 0, len(rawAddrs))
	for _, a := range rawAddrs {
		host, _, err := net.SplitHostPort(a)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
			out = append(out, ip.To4())
		}
	}
	return out
}
