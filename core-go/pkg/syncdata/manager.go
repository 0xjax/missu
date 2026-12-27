package syncdata

import (
	"context"
	"strings"
	"time"

	"app.missu/core/pkg/store"
)

// ImportResult 描述一次本地 JSON 导入合并的统计结果。
type ImportResult struct {
	LocalCount   int `json:"localCount"`
	RemoteCount  int `json:"remoteCount"`
	MergedCount  int `json:"mergedCount"`
	ChangedCount int `json:"changedCount"`
}

// Manager 统一编排本地 JSON 备份与局域网双向直连同步（零外部账号与云服务依赖）。
type Manager struct {
	Store   *store.Store
	LANHost *LANHost
	Now     func() time.Time
}

// NewManager 创建绑定到 SQLite Store 的跨端同步管理器。
func NewManager(st *store.Store) *Manager {
	m := &Manager{
		Store: st,
		Now:   time.Now,
	}
	m.LANHost = NewLANHost(st, m.now)
	return m
}

func (m *Manager) now() time.Time {
	if m != nil && m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Close 停止仍在运行的局域网同步宿主。
func (m *Manager) Close() {
	if m != nil && m.LANHost != nil {
		m.LANHost.Stop()
	}
}

// Export 导出本地 Store 的标准快照。
func (m *Manager) Export(device string) (*BackupSnapshot, error) {
	if m == nil || m.Store == nil {
		return nil, invalidArg("store is not initialized")
	}
	return ExportFromStore(m.Store, device)
}

// ImportJSON 解析外部快照并与本地 Store 做确定性无冲突合并（遵循当前同步范围开关）。
func (m *Manager) ImportJSON(raw []byte) (ImportResult, error) {
	if m == nil || m.Store == nil {
		return ImportResult{}, invalidArg("store is not initialized")
	}
	remote, err := ParseBackupJSON(raw)
	if err != nil {
		return ImportResult{}, err
	}
	local, err := ExportFromStore(m.Store, "")
	if err != nil {
		return ImportResult{}, err
	}
	scope := loadSyncScope(m.Store)
	merged, changed := MergeSnapshotsWithScope(local, remote, scope)
	if err := ApplyToStoreWithScope(m.Store, merged, scope); err != nil {
		return ImportResult{}, err
	}
	return ImportResult{
		LocalCount:   CountRecords(local),
		RemoteCount:  CountRecords(remote),
		MergedCount:  CountRecords(merged),
		ChangedCount: changed,
	}, nil
}

// RecordTombstone 记录指定同步实体的删除墓碑时间戳。
func (m *Manager) RecordTombstone(key string, deletedAt int64) error {
	if m == nil || m.Store == nil || strings.TrimSpace(key) == "" {
		return nil
	}
	if deletedAt <= 0 {
		deletedAt = m.now().UnixMilli()
	}
	tombstones, err := loadTombstones(m.Store)
	if err != nil {
		return err
	}
	if tombstones == nil {
		tombstones = make(map[string]int64)
	}
	if deletedAt > tombstones[key] {
		tombstones[key] = deletedAt
	}
	return saveTombstones(m.Store, tombstones)
}

// SyncScope 返回当前持久化的 3 项同步范围开关。
func (m *Manager) SyncScope() SyncScope {
	if m == nil || m.Store == nil {
		return DefaultSyncScope()
	}
	return loadSyncScope(m.Store)
}

// SetSyncScope 持久化 3 项同步范围开关。
func (m *Manager) SetSyncScope(scope SyncScope) error {
	if m == nil || m.Store == nil {
		return nil
	}
	return saveSyncScope(m.Store, scope)
}

// LANAutoStart 报告是否在启动桌面端时自动开启局域网同步接收。
func (m *Manager) LANAutoStart() bool {
	if m == nil || m.Store == nil {
		return false
	}
	return loadLANAutoStart(m.Store)
}

// SetLANAutoStart 持久化是否随启动自动等待局域网同步。
func (m *Manager) SetLANAutoStart(enabled bool) error {
	if m == nil || m.Store == nil {
		return nil
	}
	return saveLANAutoStart(m.Store, enabled)
}

// RemoveTrustedPeer 解除指定已配对设备的信任（留空清空全部）。
func (m *Manager) RemoveTrustedPeer(deviceID string) error {
	if m == nil || m.Store == nil {
		return nil
	}
	return removeTrustedPeer(m.Store, deviceID)
}

// LANStatus 返回当前局域网同步宿主状态（含已配对设备与最近同步摘要）。
func (m *Manager) LANStatus() LANHostStatus {
	if m == nil || m.LANHost == nil {
		return LANHostStatus{Scope: DefaultSyncScope()}
	}
	return m.LANHost.Status()
}

// StartLANHost 启动局域网持久 TLS 1.3 宿主并发布 mDNS/UDP 发现。
func (m *Manager) StartLANHost(opts LANHostOptions) (LANHostStatus, error) {
	if m == nil || m.LANHost == nil {
		return LANHostStatus{}, invalidArg("lan sync host is not initialized")
	}
	return m.LANHost.Start(opts)
}

// RefreshLANPairCode 为运行中的宿主刷新新的 6 位一次性配对码。
func (m *Manager) RefreshLANPairCode() (LANHostStatus, error) {
	if m == nil || m.LANHost == nil {
		return LANHostStatus{}, invalidArg("lan sync host is not initialized")
	}
	return m.LANHost.RefreshPairCode()
}

// StopLANHost 立即停止局域网同步宿主。
func (m *Manager) StopLANHost() LANHostStatus {
	if m == nil || m.LANHost == nil {
		return LANHostStatus{Scope: DefaultSyncScope()}
	}
	m.LANHost.Stop()
	return m.LANHost.Status()
}

// DiscoverLANPeers 扫描当前局域网内正在等待同步的 Missu 宿主。
func (m *Manager) DiscoverLANPeers(ctx context.Context, timeout time.Duration) ([]LANPeer, error) {
	return DiscoverLANPeers(ctx, timeout)
}

// PingLANPeer 探测指定局域网宿主是否在线。
func (m *Manager) PingLANPeer(ctx context.Context, address, expectedFingerprint string) (LANPingResult, error) {
	return PingLANPeer(ctx, address, expectedFingerprint)
}

// PairWithLANPeer 通过 6 位配对码完成一次配对并换取长期信任令牌。
func (m *Manager) PairWithLANPeer(
	ctx context.Context,
	address, pairCode, expectedFingerprint, deviceID, deviceName string,
) (LANPairResult, error) {
	return PairWithLANPeer(ctx, address, pairCode, expectedFingerprint, deviceID, deviceName)
}

// SyncSnapshotWithLANPeer 作为客户端将外部快照与局域网宿主做单次往返双向合并。
func (m *Manager) SyncSnapshotWithLANPeer(
	ctx context.Context,
	req LANSyncClientRequest,
) (*BackupSnapshot, LANSyncResult, error) {
	return SyncSnapshotWithPeer(ctx, req, m.now)
}

// SyncStoreWithLANPeer 作为客户端将本地 Store 与局域网宿主做单次往返双向合并并原子落盘。
func (m *Manager) SyncStoreWithLANPeer(
	ctx context.Context,
	req LANSyncClientRequest,
	device string,
) (LANSyncResult, error) {
	if m == nil || m.Store == nil {
		return LANSyncResult{}, invalidArg("store is not initialized")
	}
	localSnap, err := ExportFromStore(m.Store, device)
	if err != nil {
		return LANSyncResult{}, err
	}
	scope := loadSyncScope(m.Store)
	if req.Scope != nil {
		scope = *req.Scope
	}
	req.Snapshot = localSnap
	req.Scope = &scope
	if strings.TrimSpace(req.DeviceID) == "" {
		req.DeviceID = localSnap.DeviceID
	}
	merged, res, err := SyncSnapshotWithPeer(ctx, req, m.now)
	if err != nil {
		return LANSyncResult{}, err
	}
	if err := ApplyToStoreWithScope(m.Store, merged, res.EffectiveScope); err != nil {
		return LANSyncResult{}, err
	}
	_ = m.Store.SetJSON(store.NamespaceSync, kvKeyLastSyncAt, res.SyncedAt)
	_ = m.Store.SetJSON(store.NamespaceSync, kvKeyLastChanged, res.ChangedCount)
	if res.PeerName != "" {
		_ = m.Store.SetKV(store.NamespaceSync, kvKeyLastPeer, res.PeerName)
	}
	return res, nil
}
