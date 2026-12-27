package syncdata

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
)

const (
	// LANDiscoveryPort 是旧版 UDP 广播兜底端口（与标准 mDNS 224.0.0.251:5353 并行）。
	LANDiscoveryPort = 47829
	// LANDedicatedPort 是桌面端局域网同步的首选固定端口（被占用时回退 :0）。
	LANDedicatedPort = 47830

	lanSyncSource         = "lan_sync"
	lanDiscoveryMagic     = "missu-lan-sync-v1"
	lanPingEndpointPath   = "/missu-lan-sync/v1/ping"
	lanPairEndpointPath   = "/missu-lan-sync/v1/pair"
	lanSyncEndpointPath   = "/missu-lan-sync/v1/sync"
	lanPairCodeHeader     = "X-Missu-Pair-Code"
	lanTrustTokenHeader   = "X-Missu-Trust-Token"
	lanDeviceIDHeader     = "X-Missu-Device-Id"
	lanPairCodeTTL        = 10 * time.Minute
	lanMaxPayloadBytes    = 16 << 20 // 16 MiB
	lanMaxFailedAttempts  = 5
	lanLockoutDuration    = 30 * time.Second
	lanClockSkewWarnMs    = int64(120_000) // 2 分钟
	lanDefaultDiscoverDur = 1500 * time.Millisecond
)

// LANHostOptions 配置局域网同步宿主的可选参数与回调。
type LANHostOptions struct {
	Device        string // "windows" / "android"
	DeviceName    string // 留空时默认取主机名
	ListenAddr    string // 留空时优先监听 :47830，被占回退 0.0.0.0:0
	DiscoveryPort int    // 0 表示默认同时开启标准 mDNS + UDP :47829；< 0 表示禁用发现（单测）
	PairCodeTTL   time.Duration
	OnBeforeMerge func()
	OnMerged      func(LANSyncResult)
	OnPaired      func(TrustedPeer)
}

// TrustedPeer 表示已完成一次配对并持久化信任令牌的客户端设备（之后同步免输配对码）。
type TrustedPeer struct {
	DeviceID   string `json:"deviceId"`
	Name       string `json:"name"`
	Token      string `json:"token,omitempty"` // 对外 Status 展示时自动脱敏清空
	PairedAt   int64  `json:"pairedAt"`
	LastSyncAt int64  `json:"lastSyncAt,omitempty"`
}

// LANHostStatus 描述当前局域网同步宿主的运行状态、已配对设备与当前配对码。
type LANHostStatus struct {
	Running         bool          `json:"running"`
	HostDeviceID    string        `json:"hostDeviceId,omitempty"`
	DeviceName      string        `json:"deviceName,omitempty"`
	Port            int           `json:"port,omitempty"`
	Addresses       []string      `json:"addresses,omitempty"`
	PairCode        string        `json:"pairCode,omitempty"`
	PairCodeExpires int64         `json:"pairCodeExpires,omitempty"`
	Fingerprint     string        `json:"fingerprint,omitempty"`
	TrustedPeers    []TrustedPeer `json:"trustedPeers,omitempty"`
	AutoStart       bool          `json:"autoStart"`
	Scope           SyncScope     `json:"scope"`
	LastSyncAt      int64         `json:"lastSyncAt,omitempty"`
	LastPeer        string        `json:"lastPeer,omitempty"`
	LastChanged     int           `json:"lastChanged,omitempty"`
}

// LANPeer 描述在局域网内发现的可连接 Missu 同步宿主。
type LANPeer struct {
	HostDeviceID string `json:"hostDeviceId,omitempty"`
	Name         string `json:"name"`
	Device       string `json:"device"`
	Address      string `json:"address"` // IP:Port
	Port         int    `json:"port"`
	Fingerprint  string `json:"fingerprint,omitempty"`
}

// LANPairResult 是首次 6 位码配对成功后返回给客户端的长期信任凭据。
type LANPairResult struct {
	TrustToken   string `json:"trustToken"`
	HostDeviceID string `json:"hostDeviceId"`
	HostName     string `json:"hostName"`
	Fingerprint  string `json:"fingerprint"`
	Port         int    `json:"port"`
}

// LANPingResult 描述局域网在线探测结果。
type LANPingResult struct {
	Online          bool   `json:"online"`
	HostDeviceID    string `json:"hostDeviceId,omitempty"`
	HostName        string `json:"hostName,omitempty"`
	Fingerprint     string `json:"fingerprint,omitempty"`
	ProtocolVersion int    `json:"protocolVersion,omitempty"`
}

// LANSyncResult 描述一次局域网双向同步的结果与时钟偏差检测。
type LANSyncResult struct {
	SyncedAt         int64     `json:"syncedAt"`
	PeerName         string    `json:"peerName,omitempty"`
	EffectiveScope   SyncScope `json:"effectiveScope"`
	LocalCount       int       `json:"localCount"`
	RemoteCount      int       `json:"remoteCount"`
	MergedCount      int       `json:"mergedCount"`
	ChangedCount     int       `json:"changedCount"`
	PeerChangedCount int       `json:"peerChangedCount"`
	ServerTimeMs     int64     `json:"serverTimeMs"`
	ClockSkewMs      int64     `json:"clockSkewMs"`
	ClockSkewWarning bool      `json:"clockSkewWarning"`
}

type lanPairRequest struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
}

type lanSyncRequest struct {
	Snapshot     *BackupSnapshot `json:"snapshot"`
	Scope        *SyncScope      `json:"scope,omitempty"`
	ClientTimeMs int64           `json:"clientTimeMs"`
	ClientName   string          `json:"clientName,omitempty"`
	DeviceID     string          `json:"deviceId,omitempty"`
}

type lanSyncResponse struct {
	Merged           *BackupSnapshot `json:"merged"`
	PeerName         string          `json:"peerName,omitempty"`
	EffectiveScope   SyncScope       `json:"effectiveScope"`
	LocalCount       int             `json:"localCount"`
	RemoteCount      int             `json:"remoteCount"`
	MergedCount      int             `json:"mergedCount"`
	ChangedCount     int             `json:"changedCount"`
	PeerChangedCount int             `json:"peerChangedCount"`
	SyncedAt         int64           `json:"syncedAt"`
	ServerTimeMs     int64           `json:"serverTimeMs"`
	ClockSkewMs      int64           `json:"clockSkewMs"`
}

type lanDiscoveryProbe struct {
	Magic string `json:"magic"`
}

type lanDiscoveryReply struct {
	Magic        string `json:"magic"`
	HostDeviceID string `json:"hostDeviceId,omitempty"`
	Name         string `json:"name"`
	Device       string `json:"device"`
	Port         int    `json:"port"`
	Fingerprint  string `json:"fingerprint"`
}

type persistedTLSCert struct {
	CertDERBase64 string `json:"certDer"`
	KeyDERBase64  string `json:"keyDer"`
	Fingerprint   string `json:"fingerprint"`
}

// LANHost 在局域网内托管持久 TLS 1.3 同步服务：
// - 已配对信任设备可直接免码一键双向同步；
// - 新设备通过 6 位一次性配对码调用 /pair 换取长期信任令牌；
// - 同时通过标准 mDNS (_missu-sync._tcp.local.) 与 UDP 广播公布在线状态。
type LANHost struct {
	store *store.Store
	now   func() time.Time

	mu              sync.Mutex
	mergeMu         sync.Mutex
	running         bool
	hostDeviceID    string
	device          string
	deviceName      string
	port            int
	addresses       []string
	pairCode        string
	pairCodeExpires time.Time
	fingerprint     string
	httpSrv         *http.Server
	udpConn         *net.UDPConn
	mdns            *mdnsResponder
	onBeforeMerge   func()
	onMerged        func(LANSyncResult)
	onPaired        func(TrustedPeer)
	failedAttempts  int
	lockedUntil     time.Time
}

// NewLANHost 创建绑定到指定 Store 的局域网同步宿主控制器。
func NewLANHost(st *store.Store, now func() time.Time) *LANHost {
	if now == nil {
		now = time.Now
	}
	return &LANHost{
		store: st,
		now:   now,
	}
}

// Status 返回当前宿主状态、脱敏后的已配对设备列表、同步范围开关与最近同步摘要。
func (h *LANHost) Status() LANHostStatus {
	now := h.now()
	h.mu.Lock()
	code := ""
	var codeExp int64
	if h.running && h.pairCode != "" && (h.pairCodeExpires.IsZero() || now.Before(h.pairCodeExpires)) {
		code = h.pairCode
		if !h.pairCodeExpires.IsZero() {
			codeExp = h.pairCodeExpires.UnixMilli()
		}
	}
	st := LANHostStatus{
		Running:         h.running,
		HostDeviceID:    h.hostDeviceID,
		DeviceName:      h.deviceName,
		Port:            h.port,
		Addresses:       append([]string(nil), h.addresses...),
		PairCode:        code,
		PairCodeExpires: codeExp,
		Fingerprint:     h.fingerprint,
		Scope:           DefaultSyncScope(),
	}
	h.mu.Unlock()

	if h.store != nil {
		st.Scope = loadSyncScope(h.store)
		st.AutoStart = loadLANAutoStart(h.store)
		if peers := loadTrustedPeers(h.store); len(peers) > 0 {
			redacted := make([]TrustedPeer, 0, len(peers))
			for _, p := range peers {
				p.Token = ""
				redacted = append(redacted, p)
			}
			st.TrustedPeers = redacted
		}
		var lastAt int64
		if ok, err := h.store.GetJSON(store.NamespaceSync, kvKeyLastSyncAt, &lastAt); err == nil && ok && lastAt > 0 {
			st.LastSyncAt = lastAt
		}
		if peer, ok, err := h.store.GetKV(store.NamespaceSync, kvKeyLastPeer); err == nil && ok {
			st.LastPeer = strings.TrimSpace(peer)
		}
		var lastChanged int
		if ok, err := h.store.GetJSON(store.NamespaceSync, kvKeyLastChanged, &lastChanged); err == nil && ok {
			st.LastChanged = lastChanged
		}
	}
	return st
}

// Start 启动局域网持久 TLS 1.3 同步服务并同时发布标准 mDNS 与 UDP 发现。
func (h *LANHost) Start(opts LANHostOptions) (LANHostStatus, error) {
	if h.store == nil {
		return LANHostStatus{}, invalidArg("store is required for lan sync host")
	}
	h.Stop()

	device := strings.TrimSpace(opts.Device)
	if device == "" {
		device = "windows"
	}
	hostDeviceID, err := h.store.GetOrCreateDeviceID(device)
	if err != nil {
		return LANHostStatus{}, fmt.Errorf("lan sync: device id: %w", err)
	}
	tlsCert, fingerprint, err := loadOrCreatePersistentTLSCert(h.store)
	if err != nil {
		return LANHostStatus{}, fmt.Errorf("lan sync: tls cert: %w", err)
	}
	pairCode, err := generatePairCode()
	if err != nil {
		return LANHostStatus{}, fmt.Errorf("lan sync: pair code: %w", err)
	}

	var rawLn net.Listener
	listenAddr := strings.TrimSpace(opts.ListenAddr)
	if listenAddr != "" {
		rawLn, err = net.Listen("tcp4", listenAddr)
	} else {
		rawLn, err = net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", LANDedicatedPort))
		if err != nil {
			rawLn, err = net.Listen("tcp4", "0.0.0.0:0")
		}
	}
	if err != nil {
		return LANHostStatus{}, fmt.Errorf("lan sync: listen: %w", err)
	}
	tcpAddr, ok := rawLn.Addr().(*net.TCPAddr)
	if !ok {
		_ = rawLn.Close()
		return LANHostStatus{}, errors.New("lan sync: unexpected listener address")
	}
	port := tcpAddr.Port

	deviceName := strings.TrimSpace(opts.DeviceName)
	if deviceName == "" {
		if host, hErr := os.Hostname(); hErr == nil && strings.TrimSpace(host) != "" {
			deviceName = strings.TrimSpace(host)
		} else {
			deviceName = "Missu Desktop"
		}
	}
	pairTTL := opts.PairCodeTTL
	if pairTTL <= 0 {
		pairTTL = lanPairCodeTTL
	}

	mux := http.NewServeMux()
	mux.HandleFunc(lanPingEndpointPath, h.handlePingHTTP)
	mux.HandleFunc(lanPairEndpointPath, h.handlePairHTTP)
	mux.HandleFunc(lanSyncEndpointPath, h.handleSyncHTTP)

	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{tlsCert},
	}
	tlsLn := tls.NewListener(rawLn, tlsCfg)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	var (
		udpConn *net.UDPConn
		mdns    *mdnsResponder
	)
	discPort := opts.DiscoveryPort
	if discPort >= 0 {
		if discPort == 0 {
			discPort = LANDiscoveryPort
		}
		if uc, uErr := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: discPort}); uErr == nil {
			udpConn = uc
		}
		if resp, mErr := startMDNSResponder(deviceName, hostDeviceID, fingerprint, port); mErr == nil {
			mdns = resp
		}
	}

	addrs := collectLocalIPv4Addresses(port)

	h.mu.Lock()
	h.running = true
	h.hostDeviceID = hostDeviceID
	h.device = device
	h.deviceName = deviceName
	h.port = port
	h.addresses = addrs
	h.pairCode = pairCode
	h.pairCodeExpires = h.now().Add(pairTTL)
	h.fingerprint = fingerprint
	h.httpSrv = srv
	h.udpConn = udpConn
	h.mdns = mdns
	h.onBeforeMerge = opts.OnBeforeMerge
	h.onMerged = opts.OnMerged
	h.onPaired = opts.OnPaired
	h.failedAttempts = 0
	h.lockedUntil = time.Time{}
	h.mu.Unlock()

	go func() {
		_ = srv.Serve(tlsLn)
	}()
	if udpConn != nil {
		go h.serveUDPDiscovery(udpConn, hostDeviceID, deviceName, device, port, fingerprint)
	}

	return h.Status(), nil
}

// RefreshPairCode 为正在运行的宿主刷新一个新的 6 位 10 分钟有效配对码（不影响已配对设备）。
func (h *LANHost) RefreshPairCode() (LANHostStatus, error) {
	h.mu.Lock()
	if !h.running {
		h.mu.Unlock()
		return h.Status(), nil
	}
	code, err := generatePairCode()
	if err != nil {
		h.mu.Unlock()
		return h.Status(), err
	}
	h.pairCode = code
	h.pairCodeExpires = h.now().Add(lanPairCodeTTL)
	h.failedAttempts = 0
	h.lockedUntil = time.Time{}
	h.mu.Unlock()
	return h.Status(), nil
}

// Stop 关闭局域网同步宿主并释放端口、mDNS 与 UDP 发现套接字。
func (h *LANHost) Stop() {
	h.mu.Lock()
	srv := h.httpSrv
	uc := h.udpConn
	mdns := h.mdns
	h.running = false
	h.port = 0
	h.addresses = nil
	h.pairCode = ""
	h.pairCodeExpires = time.Time{}
	h.httpSrv = nil
	h.udpConn = nil
	h.mdns = nil
	h.onBeforeMerge = nil
	h.onMerged = nil
	h.onPaired = nil
	h.failedAttempts = 0
	h.lockedUntil = time.Time{}
	h.mu.Unlock()

	if mdns != nil {
		mdns.Stop()
	}
	if uc != nil {
		_ = uc.Close()
	}
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
}

func (h *LANHost) serveUDPDiscovery(conn *net.UDPConn, hostID, name, device string, port int, fingerprint string) {
	replyBytes, err := json.Marshal(lanDiscoveryReply{
		Magic:        lanDiscoveryMagic,
		HostDeviceID: hostID,
		Name:         name,
		Device:       device,
		Port:         port,
		Fingerprint:  fingerprint,
	})
	if err != nil {
		return
	}
	buf := make([]byte, 1024)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		var probe lanDiscoveryProbe
		if json.Unmarshal(buf[:n], &probe) != nil || probe.Magic != lanDiscoveryMagic {
			continue
		}
		_, _ = conn.WriteToUDP(replyBytes, remoteAddr)
	}
}

func (h *LANHost) handlePingHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeLANError(w, http.StatusMethodNotAllowed, contract.ErrInvalidArgument, "method not allowed")
		return
	}
	h.mu.Lock()
	running := h.running
	hostID := h.hostDeviceID
	name := h.deviceName
	fp := h.fingerprint
	h.mu.Unlock()
	if !running {
		writeLANError(w, http.StatusServiceUnavailable, contract.ErrSessionExpired, "lan sync host stopped")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(LANPingResult{
		Online:          true,
		HostDeviceID:    hostID,
		HostName:        name,
		Fingerprint:     fp,
		ProtocolVersion: 2,
	})
}

func (h *LANHost) handlePairHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeLANError(w, http.StatusMethodNotAllowed, contract.ErrInvalidArgument, "method not allowed")
		return
	}

	if err := h.verifyPairCode(r.Header.Get(lanPairCodeHeader)); err != nil {
		status := http.StatusUnauthorized
		if contract.HasCode(err, contract.ErrSessionExpired) {
			status = http.StatusGone
		}
		writeLANError(w, status, contract.AsAPIError(err).Code, err.Error())
		return
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, 16*1024))
	if err != nil {
		writeLANError(w, http.StatusBadRequest, contract.ErrInvalidArgument, "failed to read pair body")
		return
	}
	var req lanPairRequest
	if err := json.Unmarshal(raw, &req); err != nil || strings.TrimSpace(req.DeviceID) == "" {
		writeLANError(w, http.StatusBadRequest, contract.ErrInvalidArgument, "deviceId is required")
		return
	}

	tokBytes := make([]byte, 32)
	if _, err := rand.Read(tokBytes); err != nil {
		writeLANError(w, http.StatusInternalServerError, contract.ErrInternal, "generate trust token failed")
		return
	}
	token := hex.EncodeToString(tokBytes)
	peerName := strings.TrimSpace(req.DeviceName)
	if peerName == "" {
		peerName = "Android"
	}
	peer := TrustedPeer{
		DeviceID: strings.TrimSpace(req.DeviceID),
		Name:     peerName,
		Token:    token,
		PairedAt: h.now().UnixMilli(),
	}
	if err := upsertTrustedPeer(h.store, peer); err != nil {
		writeLANError(w, http.StatusInternalServerError, contract.ErrInternal, err.Error())
		return
	}

	h.mu.Lock()
	hostID := h.hostDeviceID
	hostName := h.deviceName
	fp := h.fingerprint
	port := h.port
	onPaired := h.onPaired
	h.mu.Unlock()

	if onPaired != nil {
		redacted := peer
		redacted.Token = ""
		go onPaired(redacted)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(LANPairResult{
		TrustToken:   token,
		HostDeviceID: hostID,
		HostName:     hostName,
		Fingerprint:  fp,
		Port:         port,
	})
}

func (h *LANHost) verifyPairCode(providedRaw string) error {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.running {
		return contract.NewSessionExpiredError(lanSyncSource)
	}
	if !h.lockedUntil.IsZero() && now.Before(h.lockedUntil) {
		return contract.NewInvalidCredentialsError(lanSyncSource)
	}
	if h.pairCode == "" || (!h.pairCodeExpires.IsZero() && now.After(h.pairCodeExpires)) {
		return contract.NewSessionExpiredError(lanSyncSource)
	}
	provided := strings.TrimSpace(providedRaw)
	if len(provided) != len(h.pairCode) || subtle.ConstantTimeCompare([]byte(provided), []byte(h.pairCode)) != 1 {
		h.failedAttempts++
		if h.failedAttempts >= lanMaxFailedAttempts {
			h.lockedUntil = now.Add(lanLockoutDuration)
			h.failedAttempts = 0
		}
		return contract.NewInvalidCredentialsError(lanSyncSource)
	}
	h.failedAttempts = 0
	return nil
}

func (h *LANHost) verifyTrustToken(deviceID, token string) (*TrustedPeer, bool) {
	cleanID := strings.TrimSpace(deviceID)
	cleanTok := strings.TrimSpace(token)
	if cleanID == "" || cleanTok == "" || h.store == nil {
		return nil, false
	}
	peers := loadTrustedPeers(h.store)
	for i := range peers {
		if peers[i].DeviceID == cleanID && len(peers[i].Token) == len(cleanTok) &&
			subtle.ConstantTimeCompare([]byte(peers[i].Token), []byte(cleanTok)) == 1 {
			p := peers[i]
			return &p, true
		}
	}
	return nil, false
}

func (h *LANHost) handleSyncHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeLANError(w, http.StatusMethodNotAllowed, contract.ErrInvalidArgument, "method not allowed")
		return
	}

	h.mu.Lock()
	running := h.running
	device := h.device
	deviceName := h.deviceName
	onBeforeMerge := h.onBeforeMerge
	onMerged := h.onMerged
	h.mu.Unlock()
	if !running {
		writeLANError(w, http.StatusGone, contract.ErrSessionExpired, "lan sync session stopped")
		return
	}

	// 优先验证已配对的长期 TrustToken；未传 TrustToken 时兼容 6 位配对码直连。
	var trusted *TrustedPeer
	if tok := strings.TrimSpace(r.Header.Get(lanTrustTokenHeader)); tok != "" {
		devID := strings.TrimSpace(r.Header.Get(lanDeviceIDHeader))
		p, ok := h.verifyTrustToken(devID, tok)
		if !ok {
			writeLANError(w, http.StatusUnauthorized, contract.ErrInvalidCredentials, "trust token revoked or invalid")
			return
		}
		trusted = p
	} else {
		if err := h.verifyPairCode(r.Header.Get(lanPairCodeHeader)); err != nil {
			status := http.StatusUnauthorized
			if contract.HasCode(err, contract.ErrSessionExpired) {
				status = http.StatusGone
			}
			writeLANError(w, status, contract.AsAPIError(err).Code, err.Error())
			return
		}
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, lanMaxPayloadBytes+1))
	if err != nil {
		writeLANError(w, http.StatusBadRequest, contract.ErrInvalidArgument, "failed to read request body")
		return
	}
	if len(raw) > lanMaxPayloadBytes {
		writeLANError(w, http.StatusRequestEntityTooLarge, contract.ErrInvalidArgument, "sync payload exceeds 16 MiB")
		return
	}

	var req lanSyncRequest
	if err := json.Unmarshal(raw, &req); err != nil || req.Snapshot == nil {
		writeLANError(w, http.StatusBadRequest, contract.ErrInvalidArgument, "invalid sync snapshot payload")
		return
	}
	if req.Snapshot.SchemaVersion < 1 || req.Snapshot.SchemaVersion > CurrentSchemaVersion {
		writeLANError(w, http.StatusBadRequest, contract.ErrInvalidArgument, "unsupported snapshot schemaVersion")
		return
	}

	hostScope := loadSyncScope(h.store)
	clientScope := DefaultSyncScope()
	if req.Scope != nil {
		clientScope = *req.Scope
	}
	effectiveScope := hostScope.Intersect(clientScope)

	h.mergeMu.Lock()
	defer h.mergeMu.Unlock()

	if onBeforeMerge != nil {
		onBeforeMerge()
	}

	hostSnap, err := ExportFromStore(h.store, device)
	if err != nil {
		writeLANError(w, http.StatusInternalServerError, contract.ErrInternal, err.Error())
		return
	}
	normalizeSnapshot(req.Snapshot)
	mergedForHost, hostChanged := MergeSnapshotsWithScope(hostSnap, req.Snapshot, effectiveScope)
	mergedForPeer, peerChanged := MergeSnapshotsWithScope(req.Snapshot, hostSnap, effectiveScope)

	if err := ApplyToStoreWithScope(h.store, mergedForHost, effectiveScope); err != nil {
		writeLANError(w, http.StatusInternalServerError, contract.ErrInternal, err.Error())
		return
	}

	serverNowMs := h.now().UnixMilli()
	var clockSkewMs int64
	if req.ClientTimeMs > 0 {
		clockSkewMs = serverNowMs - req.ClientTimeMs
	}
	peerLabel := strings.TrimSpace(req.ClientName)
	if peerLabel == "" && trusted != nil {
		peerLabel = trusted.Name
	}
	if peerLabel == "" {
		peerLabel = strings.TrimSpace(req.Snapshot.Device)
	}
	_ = h.store.SetJSON(store.NamespaceSync, kvKeyLastSyncAt, serverNowMs)
	_ = h.store.SetJSON(store.NamespaceSync, kvKeyLastChanged, hostChanged)
	if peerLabel != "" {
		_ = h.store.SetKV(store.NamespaceSync, kvKeyLastPeer, peerLabel)
	}
	if trusted != nil {
		trusted.LastSyncAt = serverNowMs
		_ = upsertTrustedPeer(h.store, *trusted)
	}

	hostRes := LANSyncResult{
		SyncedAt:         serverNowMs,
		PeerName:         peerLabel,
		EffectiveScope:   effectiveScope,
		LocalCount:       CountRecords(hostSnap),
		RemoteCount:      CountRecords(req.Snapshot),
		MergedCount:      CountRecords(mergedForHost),
		ChangedCount:     hostChanged,
		PeerChangedCount: peerChanged,
		ServerTimeMs:     serverNowMs,
		ClockSkewMs:      clockSkewMs,
		ClockSkewWarning: absInt64(clockSkewMs) > lanClockSkewWarnMs,
	}
	if onMerged != nil {
		go onMerged(hostRes)
	}

	resp := lanSyncResponse{
		Merged:           mergedForPeer,
		PeerName:         deviceName,
		EffectiveScope:   effectiveScope,
		LocalCount:       CountRecords(req.Snapshot),
		RemoteCount:      CountRecords(hostSnap),
		MergedCount:      CountRecords(mergedForPeer),
		ChangedCount:     peerChanged,
		PeerChangedCount: hostChanged,
		SyncedAt:         serverNowMs,
		ServerTimeMs:     serverNowMs,
		ClockSkewMs:      clockSkewMs,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func writeLANError(w http.ResponseWriter, status int, code contract.ErrorCode, detail string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Code   contract.ErrorCode `json:"code"`
		Detail string             `json:"detail"`
	}{
		Code:   code,
		Detail: detail,
	})
}

func newLANHTTPClient(expectedFingerprint string, timeout time.Duration) (*http.Client, func()) {
	expectedFP := strings.ToLower(strings.TrimSpace(expectedFingerprint))
	transport := &http.Transport{
		// NOTE: 局域网直连显式禁用系统代理，防止代理软件劫持内网 IP。
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: 15 * time.Second,
		}).DialContext,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS13,
			InsecureSkipVerify: true, // 自签名持久证书由 VerifyPeerCertificate 校验指纹 + 配对码/信任令牌认证
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("lan sync peer presented no certificate")
				}
				if expectedFP == "" {
					return nil
				}
				sum := sha256.Sum256(rawCerts[0])
				gotFP := hex.EncodeToString(sum[:])
				if subtle.ConstantTimeCompare([]byte(gotFP), []byte(expectedFP)) != 1 {
					return errors.New("lan sync peer certificate fingerprint mismatch")
				}
				return nil
			},
		},
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
	return client, transport.CloseIdleConnections
}

// PingLANPeer 快速探测已配对的局域网宿主是否在线（< 2s）。
func PingLANPeer(ctx context.Context, address, expectedFingerprint string) (LANPingResult, error) {
	cleanAddr := normalizeLANAddress(address)
	if cleanAddr == "" {
		return LANPingResult{}, invalidArg("lan sync target address is required")
	}
	client, cleanup := newLANHTTPClient(expectedFingerprint, 2500*time.Millisecond)
	defer cleanup()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+cleanAddr+lanPingEndpointPath, nil)
	if err != nil {
		return LANPingResult{}, invalidArg(err.Error())
	}
	resp, err := client.Do(req)
	if err != nil {
		return LANPingResult{Online: false}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return LANPingResult{Online: false}, nil
	}
	var out LANPingResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&out); err != nil {
		return LANPingResult{Online: false}, nil
	}
	return out, nil
}

// PairWithLANPeer 使用 6 位配对码完成一次配对并换取长期信任令牌。
func PairWithLANPeer(
	ctx context.Context,
	address, pairCode, expectedFingerprint, deviceID, deviceName string,
) (LANPairResult, error) {
	cleanAddr := normalizeLANAddress(address)
	if cleanAddr == "" {
		return LANPairResult{}, invalidArg("lan sync target address is required")
	}
	cleanCode := strings.TrimSpace(pairCode)
	if cleanCode == "" {
		return LANPairResult{}, invalidArg("lan sync pair code is required")
	}
	if strings.TrimSpace(deviceID) == "" {
		return LANPairResult{}, invalidArg("deviceId is required")
	}
	bodyBytes, err := json.Marshal(lanPairRequest{
		DeviceID:   strings.TrimSpace(deviceID),
		DeviceName: strings.TrimSpace(deviceName),
	})
	if err != nil {
		return LANPairResult{}, err
	}

	client, cleanup := newLANHTTPClient(expectedFingerprint, 10*time.Second)
	defer cleanup()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+cleanAddr+lanPairEndpointPath, bytes.NewReader(bodyBytes))
	if err != nil {
		return LANPairResult{}, invalidArg(err.Error())
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set(lanPairCodeHeader, cleanCode)

	resp, err := client.Do(req)
	if err != nil {
		return LANPairResult{}, contract.NewNetworkError(lanSyncSource, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	if err != nil {
		return LANPairResult{}, contract.NewNetworkError(lanSyncSource, err)
	}
	if resp.StatusCode != http.StatusOK {
		return LANPairResult{}, parseLANHTTPError(resp.StatusCode, raw)
	}
	var out LANPairResult
	if err := json.Unmarshal(raw, &out); err != nil || out.TrustToken == "" {
		return LANPairResult{}, contract.NewParseEmptyError(lanSyncSource, "invalid pair response")
	}
	return out, nil
}

// DiscoverLANPeers 通过 UDP 广播 + 活动网卡子网定向广播探测局域网内的 Missu 同步宿主（mDNS 的补充通道）。
func DiscoverLANPeers(ctx context.Context, timeout time.Duration) ([]LANPeer, error) {
	if timeout <= 0 {
		timeout = lanDefaultDiscoverDur
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, contract.NewNetworkError(lanSyncSource, err)
	}
	defer conn.Close()

	probeBytes, _ := json.Marshal(lanDiscoveryProbe{Magic: lanDiscoveryMagic})
	targets := collectBroadcastTargets(LANDiscoveryPort)
	for _, dst := range targets {
		_, _ = conn.WriteToUDP(probeBytes, dst)
	}

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetReadDeadline(deadline)

	seen := make(map[string]LANPeer)
	buf := make([]byte, 2048)
	for {
		if ctx.Err() != nil {
			break
		}
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			break
		}
		var rep lanDiscoveryReply
		if json.Unmarshal(buf[:n], &rep) != nil || rep.Magic != lanDiscoveryMagic || rep.Port <= 0 {
			continue
		}
		addr := net.JoinHostPort(remoteAddr.IP.String(), fmt.Sprintf("%d", rep.Port))
		seen[addr] = LANPeer{
			HostDeviceID: strings.TrimSpace(rep.HostDeviceID),
			Name:         strings.TrimSpace(rep.Name),
			Device:       strings.TrimSpace(rep.Device),
			Address:      addr,
			Port:         rep.Port,
			Fingerprint:  strings.TrimSpace(rep.Fingerprint),
		}
	}

	out := make([]LANPeer, 0, len(seen))
	for _, p := range seen {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Address < out[j].Address
	})
	return out, nil
}

// LANSyncClientRequest 封装局域网客户端双向同步参数（支持长期 TrustToken 免码直连或 6 位配对码直连）。
type LANSyncClientRequest struct {
	Address             string
	PairCode            string
	TrustToken          string
	DeviceID            string
	ClientName          string
	ExpectedFingerprint string
	Scope               *SyncScope
	Snapshot            *BackupSnapshot
}

// SyncSnapshotWithPeer 向目标局域网宿主发起加密 TLS 1.3 双向同步请求并返回合并后的快照。
func SyncSnapshotWithPeer(
	ctx context.Context,
	req LANSyncClientRequest,
	nowFn func() time.Time,
) (*BackupSnapshot, LANSyncResult, error) {
	if nowFn == nil {
		nowFn = time.Now
	}
	cleanAddr := normalizeLANAddress(req.Address)
	if cleanAddr == "" {
		return nil, LANSyncResult{}, invalidArg("lan sync target address is required")
	}
	cleanTok := strings.TrimSpace(req.TrustToken)
	cleanCode := strings.TrimSpace(req.PairCode)
	if cleanTok == "" && cleanCode == "" {
		return nil, LANSyncResult{}, invalidArg("lan sync trustToken or pairCode is required")
	}
	if req.Snapshot == nil {
		return nil, LANSyncResult{}, invalidArg("local snapshot is required")
	}
	normalizeSnapshot(req.Snapshot)

	clientName := strings.TrimSpace(req.ClientName)
	if clientName == "" {
		clientName, _ = os.Hostname()
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" {
		deviceID = strings.TrimSpace(req.Snapshot.DeviceID)
	}
	reqBody, err := json.Marshal(lanSyncRequest{
		Snapshot:     req.Snapshot,
		Scope:        req.Scope,
		ClientTimeMs: nowFn().UnixMilli(),
		ClientName:   strings.TrimSpace(clientName),
		DeviceID:     deviceID,
	})
	if err != nil {
		return nil, LANSyncResult{}, err
	}

	httpClient, cleanup := newLANHTTPClient(req.ExpectedFingerprint, 30*time.Second)
	defer cleanup()

	endpoint := "https://" + cleanAddr + lanSyncEndpointPath
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, LANSyncResult{}, invalidArg(fmt.Sprintf("invalid lan sync address: %v", err))
	}
	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	if cleanTok != "" {
		httpReq.Header.Set(lanTrustTokenHeader, cleanTok)
		httpReq.Header.Set(lanDeviceIDHeader, deviceID)
	} else {
		httpReq.Header.Set(lanPairCodeHeader, cleanCode)
	}

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, LANSyncResult{}, contract.NewNetworkError(lanSyncSource, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, lanMaxPayloadBytes+1))
	if err != nil {
		return nil, LANSyncResult{}, contract.NewNetworkError(lanSyncSource, err)
	}
	if len(body) > lanMaxPayloadBytes {
		return nil, LANSyncResult{}, invalidArg("lan sync response exceeds 16 MiB")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, LANSyncResult{}, parseLANHTTPError(resp.StatusCode, body)
	}

	var parsed lanSyncResponse
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Merged == nil {
		return nil, LANSyncResult{}, contract.NewParseEmptyError(lanSyncSource, "invalid lan sync response")
	}
	normalizeSnapshot(parsed.Merged)

	res := LANSyncResult{
		SyncedAt:         parsed.SyncedAt,
		PeerName:         strings.TrimSpace(parsed.PeerName),
		EffectiveScope:   parsed.EffectiveScope,
		LocalCount:       parsed.LocalCount,
		RemoteCount:      parsed.RemoteCount,
		MergedCount:      parsed.MergedCount,
		ChangedCount:     parsed.ChangedCount,
		PeerChangedCount: parsed.PeerChangedCount,
		ServerTimeMs:     parsed.ServerTimeMs,
		ClockSkewMs:      parsed.ClockSkewMs,
		ClockSkewWarning: absInt64(parsed.ClockSkewMs) > lanClockSkewWarnMs,
	}
	return parsed.Merged, res, nil
}

func parseLANHTTPError(status int, body []byte) error {
	var errPayload struct {
		Code   contract.ErrorCode `json:"code"`
		Detail string             `json:"detail"`
	}
	if json.Unmarshal(body, &errPayload) == nil && errPayload.Code != "" {
		return &contract.APIError{
			Code:       errPayload.Code,
			HTTPStatus: status,
			Source:     lanSyncSource,
			Detail:     errPayload.Detail,
			Retryable:  status >= 500,
		}
	}
	if status == http.StatusUnauthorized || status == http.StatusTooManyRequests {
		return contract.NewInvalidCredentialsError(lanSyncSource)
	}
	if status == http.StatusGone {
		return contract.NewSessionExpiredError(lanSyncSource)
	}
	return contract.NewHTTPStatusError(lanSyncSource, status, string(body))
}

func loadSyncScope(st *store.Store) SyncScope {
	def := DefaultSyncScope()
	if st == nil {
		return def
	}
	var loaded SyncScope
	ok, err := st.GetJSON(store.NamespaceSync, kvKeySyncScope, &loaded)
	if err != nil || !ok {
		return def
	}
	return loaded
}

func saveSyncScope(st *store.Store, scope SyncScope) error {
	if st == nil {
		return nil
	}
	return st.SetJSON(store.NamespaceSync, kvKeySyncScope, scope)
}

func loadLANAutoStart(st *store.Store) bool {
	if st == nil {
		return false
	}
	var v bool
	ok, err := st.GetJSON(store.NamespaceSync, kvKeyLANAutoStart, &v)
	if err != nil || !ok {
		return false
	}
	return v
}

func saveLANAutoStart(st *store.Store, enabled bool) error {
	if st == nil {
		return nil
	}
	return st.SetJSON(store.NamespaceSync, kvKeyLANAutoStart, enabled)
}

func loadTrustedPeers(st *store.Store) []TrustedPeer {
	if st == nil {
		return nil
	}
	var peers []TrustedPeer
	ok, err := st.GetJSON(store.NamespaceSync, kvKeyTrustedPeers, &peers)
	if err != nil || !ok {
		return nil
	}
	return peers
}

func saveTrustedPeers(st *store.Store, peers []TrustedPeer) error {
	if st == nil {
		return nil
	}
	if len(peers) == 0 {
		return st.DeleteKV(store.NamespaceSync, kvKeyTrustedPeers)
	}
	return st.SetJSON(store.NamespaceSync, kvKeyTrustedPeers, peers)
}

func upsertTrustedPeer(st *store.Store, peer TrustedPeer) error {
	if st == nil || strings.TrimSpace(peer.DeviceID) == "" {
		return nil
	}
	peers := loadTrustedPeers(st)
	updated := false
	for i := range peers {
		if peers[i].DeviceID == peer.DeviceID {
			if peer.Token == "" {
				peer.Token = peers[i].Token
			}
			if peer.PairedAt == 0 {
				peer.PairedAt = peers[i].PairedAt
			}
			peers[i] = peer
			updated = true
			break
		}
	}
	if !updated {
		peers = append(peers, peer)
	}
	return saveTrustedPeers(st, peers)
}

func removeTrustedPeer(st *store.Store, deviceID string) error {
	if st == nil {
		return nil
	}
	cleanID := strings.TrimSpace(deviceID)
	if cleanID == "" {
		return st.DeleteKV(store.NamespaceSync, kvKeyTrustedPeers)
	}
	peers := loadTrustedPeers(st)
	out := make([]TrustedPeer, 0, len(peers))
	for _, p := range peers {
		if p.DeviceID != cleanID {
			out = append(out, p)
		}
	}
	return saveTrustedPeers(st, out)
}

func loadOrCreatePersistentTLSCert(st *store.Store) (tls.Certificate, string, error) {
	if st != nil {
		var saved persistedTLSCert
		if ok, err := st.GetJSON(store.NamespaceSync, kvKeyLANTLSCert, &saved); err == nil && ok && saved.CertDERBase64 != "" && saved.KeyDERBase64 != "" {
			certDER, err1 := base64.StdEncoding.DecodeString(saved.CertDERBase64)
			keyDER, err2 := base64.StdEncoding.DecodeString(saved.KeyDERBase64)
			if err1 == nil && err2 == nil {
				if parsedCert, err3 := x509.ParseCertificate(certDER); err3 == nil && time.Now().Add(7*24*time.Hour).Before(parsedCert.NotAfter) {
					if priv, err4 := x509.ParseECPrivateKey(keyDER); err4 == nil {
						sum := sha256.Sum256(certDER)
						fp := hex.EncodeToString(sum[:])
						return tls.Certificate{
							Certificate: [][]byte{certDER},
							PrivateKey:  priv,
						}, fp, nil
					}
				}
			}
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject:      pkix.Name{CommonName: "missu-lan-sync"},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(3650 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(der)
	fp := hex.EncodeToString(sum[:])
	if st != nil {
		if keyDER, kErr := x509.MarshalECPrivateKey(priv); kErr == nil {
			_ = st.SetJSON(store.NamespaceSync, kvKeyLANTLSCert, persistedTLSCert{
				CertDERBase64: base64.StdEncoding.EncodeToString(der),
				KeyDERBase64:  base64.StdEncoding.EncodeToString(keyDER),
				Fingerprint:   fp,
			})
		}
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}, fp, nil
}

func normalizeLANAddress(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func generatePairCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func collectLocalIPv4Addresses(port int) []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type scoredIP struct {
		ip    string
		score int
	}
	var found []scoredIP
	seen := make(map[string]struct{})
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		lowerName := strings.ToLower(iface.Name)
		isVirtual := strings.Contains(lowerName, "vethernet") ||
			strings.Contains(lowerName, "wsl") ||
			strings.Contains(lowerName, "docker") ||
			strings.Contains(lowerName, "virtual") ||
			strings.Contains(lowerName, "vmware") ||
			strings.Contains(lowerName, "hyper-v") ||
			strings.Contains(lowerName, "tailscale") ||
			strings.Contains(lowerName, "wintun") ||
			strings.Contains(lowerName, "utun")
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := v4.String()
			if _, dup := seen[ipStr]; dup {
				continue
			}
			seen[ipStr] = struct{}{}
			score := 10
			if isPrivateIPv4(v4) {
				score = 1
			}
			if isVirtual {
				score += 5
			}
			found = append(found, scoredIP{ip: ipStr, score: score})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score < found[j].score
		}
		return found[i].ip < found[j].ip
	})
	out := make([]string, 0, len(found))
	for _, item := range found {
		out = append(out, net.JoinHostPort(item.ip, fmt.Sprintf("%d", port)))
	}
	return out
}

func collectBroadcastTargets(port int) []*net.UDPAddr {
	seen := make(map[string]struct{})
	var targets []*net.UDPAddr
	add := func(ip net.IP) {
		v4 := ip.To4()
		if v4 == nil {
			return
		}
		s := v4.String()
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		targets = append(targets, &net.UDPAddr{IP: v4, Port: port})
	}
	add(net.IPv4bcast)
	ifaces, err := net.Interfaces()
	if err != nil {
		return targets
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || len(ipNet.Mask) != 4 || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			bcast := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				bcast[i] = v4[i] | ^ipNet.Mask[i]
			}
			add(bcast)
		}
	}
	return targets
}

func isPrivateIPv4(ip net.IP) bool {
	if ip[0] == 10 {
		return true
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return true
	}
	if ip[0] == 192 && ip[1] == 168 {
		return true
	}
	return false
}

func absInt64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
