package comic

import (
	"container/list"
	"context"
	"net/http"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	detailCacheLimit = 16
	detailCacheTTL   = 5 * time.Minute
)

// ClientFactoryOptions 配置默认十源漫画仓库共用的底层网络与验证回调。
type ClientFactoryOptions struct {
	HTTPClient *http.Client
	Config     *contract.RuntimeConfig
	Challenge  contract.ChallengeHandler
}

type detailCacheKey struct {
	source contract.ComicSourceID
	id     string
}

type cachedDetailEntry struct {
	key      detailCacheKey
	detail   *contract.ComicDetail
	storedAt time.Time
}

// Repository 管理全部已注册漫画源，并提供与 Android ComicRepository 同构的 16 条 / 5 分钟 TTL LRU 详情缓存。
type Repository struct {
	available []contract.ComicSourceAPI
	byID      map[contract.ComicSourceID]contract.ComicSourceAPI

	cacheMu sync.Mutex
	lru     *list.List
	entries map[detailCacheKey]*list.Element
	now     func() time.Time
}

// NewRepository 按传入顺序注册去重后的漫画源列表。
func NewRepository(sources []contract.ComicSourceAPI) *Repository {
	seen := make(map[contract.ComicSourceID]bool, len(sources))
	avail := make([]contract.ComicSourceAPI, 0, len(sources))
	byID := make(map[contract.ComicSourceID]contract.ComicSourceAPI, len(sources))
	for _, src := range sources {
		if src == nil {
			continue
		}
		id := src.Meta().ID
		if seen[id] {
			continue
		}
		seen[id] = true
		avail = append(avail, src)
		byID[id] = src
	}
	return &Repository{
		available: avail,
		byID:      byID,
		lru:       list.New(),
		entries:   make(map[detailCacheKey]*list.Element, detailCacheLimit+8),
		now:       time.Now,
	}
}

// NewDefaultRepository 按 contract.AllComicSources 固定十源顺序构建默认漫画仓库。
func NewDefaultRepository(opts ClientFactoryOptions) *Repository {
	makeClient := func(id contract.ComicSourceID, ua string, kind contract.ChallengeKind) *netx.SourceHTTPClient {
		return netx.NewSourceHTTPClient(netx.SourceClientOptions{
			HTTPClient:    opts.HTTPClient,
			Config:        opts.Config,
			Challenge:     opts.Challenge,
			Source:        string(id),
			UserAgent:     ua,
			ChallengeKind: kind,
		})
	}
	stdClient := func(id contract.ComicSourceID) *netx.SourceHTTPClient {
		return makeClient(id, "", contract.ChallengeCloudflare)
	}

	return NewRepository([]contract.ComicSourceAPI{
		NewCopyComicAPI(stdClient(contract.ComicSourceCopy)),
		NewWebtoonsAPI(stdClient(contract.ComicSourceWebtoons)),
		NewDingManhuaAPI(stdClient(contract.ComicSourceDingManhua)),
		NewMyComicAPI(stdClient(contract.ComicSourceMyComic)),
		NewKalamComicAPI(makeClient(contract.ComicSourceKalam, contract.KalamUserAgent, contract.ChallengeAccessButton)),
		NewComixAPI(stdClient(contract.ComicSourceComix)),
		NewAsuraScansAPI(stdClient(contract.ComicSourceAsura)),
		NewLagoonScansAPI(stdClient(contract.ComicSourceLagoon)),
		NewToonzAPI(stdClient(contract.ComicSourceToonz)),
		NewManhwaDenAPI(stdClient(contract.ComicSourceManhwaDen)),
	})
}

// Available 按固定顺序返回所有可用漫画源。
func (r *Repository) Available() []contract.ComicSourceAPI {
	out := make([]contract.ComicSourceAPI, len(r.available))
	copy(out, r.available)
	return out
}

// Metas 按固定顺序返回所有可用漫画源的元信息。
func (r *Repository) Metas() []contract.ComicSourceMeta {
	out := make([]contract.ComicSourceMeta, len(r.available))
	for i, s := range r.available {
		out[i] = s.Meta()
	}
	return out
}

// Get 按源标识查找对应漫画源。
func (r *Repository) Get(id contract.ComicSourceID) (contract.ComicSourceAPI, bool) {
	api, ok := r.byID[id]
	return api, ok
}

// CachedDetail 读取短期内存详情缓存（命中时刷新 LRU 顺序；超过 5 分钟 TTL 自动淘汰）。
func (r *Repository) CachedDetail(source contract.ComicSourceID, id string) (*contract.ComicDetail, bool) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()

	key := detailCacheKey{source: source, id: id}
	elem, ok := r.entries[key]
	if !ok {
		return nil, false
	}
	entry := elem.Value.(*cachedDetailEntry)
	if r.now().Sub(entry.storedAt) > detailCacheTTL {
		r.lru.Remove(elem)
		delete(r.entries, key)
		return nil, false
	}
	r.lru.MoveToFront(elem)
	return entry.detail, true
}

// CacheDetail 写入或更新详情缓存，超过 16 条容量上限时淘汰最久未访问条目。
func (r *Repository) CacheDetail(source contract.ComicSourceID, detail *contract.ComicDetail) {
	if detail == nil {
		return
	}
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()

	key := detailCacheKey{source: source, id: detail.ID}
	now := r.now()
	if elem, ok := r.entries[key]; ok {
		entry := elem.Value.(*cachedDetailEntry)
		entry.detail = detail
		entry.storedAt = now
		r.lru.MoveToFront(elem)
		return
	}
	entry := &cachedDetailEntry{key: key, detail: detail, storedAt: now}
	elem := r.lru.PushFront(entry)
	r.entries[key] = elem
	for r.lru.Len() > detailCacheLimit {
		back := r.lru.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*cachedDetailEntry)
		r.lru.Remove(back)
		delete(r.entries, evicted.key)
	}
}

// InvalidateDetail 清除指定作品的详情缓存。
func (r *Repository) InvalidateDetail(source contract.ComicSourceID, id string) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()

	key := detailCacheKey{source: source, id: id}
	if elem, ok := r.entries[key]; ok {
		r.lru.Remove(elem)
		delete(r.entries, key)
	}
}

// GetDetail 优先命中短期缓存，未命中时拉取对应漫画源并回填缓存。
func (r *Repository) GetDetail(ctx context.Context, source contract.ComicSourceID, id string) (*contract.ComicDetail, error) {
	if cached, ok := r.CachedDetail(source, id); ok {
		return cached, nil
	}
	api, ok := r.Get(source)
	if !ok {
		return nil, &contract.APIError{
			Code:   contract.ErrNotFound,
			Source: string(source),
			Detail: "unknown comic source",
		}
	}
	detail, err := api.GetDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	r.CacheDetail(source, detail)
	return detail, nil
}
