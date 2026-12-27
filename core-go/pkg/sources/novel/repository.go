package novel

import (
	"fmt"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

// Repository 聚合全部小说源适配器（与 Android NovelRepository 1:1 同构）。
type Repository struct {
	available []contract.NovelSourceAPI
	byID      map[contract.NovelSourceID]contract.NovelSourceAPI
}

// NewRepository 按 DESIGN.md 规定的七源固定顺序初始化小说仓库：
// 搬山人 / 禁忌书屋 / Asura Novels / 爱下电子书 / 全本小说 / 小说狂人 / 52书库。
func NewRepository(client *netx.SourceHTTPClient) *Repository {
	if client == nil {
		client = netx.NewSourceHTTPClient(netx.SourceClientOptions{})
	}
	return NewRepositoryWithSources(
		NewBanshanrenAPI(client),
		NewCool18API(client),
		NewAsuraNovelAPI(client),
		NewIxdzsAPI(client),
		NewQb5API(client),
		NewCzbooksAPI(client),
		NewShuku52API(client),
	)
}

// NewRepositoryWithSources 使用自定义小说源列表构建仓库，按源 ID 去重并保持传入顺序。
func NewRepositoryWithSources(sources ...contract.NovelSourceAPI) *Repository {
	available := make([]contract.NovelSourceAPI, 0, len(sources))
	byID := make(map[contract.NovelSourceID]contract.NovelSourceAPI, len(sources))
	for _, s := range sources {
		if s == nil {
			continue
		}
		id := s.Meta().ID
		if _, exists := byID[id]; exists {
			continue
		}
		byID[id] = s
		available = append(available, s)
	}
	return &Repository{
		available: available,
		byID:      byID,
	}
}

// Available 返回按固定顺序排列的全部可用小说源。
func (r *Repository) Available() []contract.NovelSourceAPI {
	out := make([]contract.NovelSourceAPI, len(r.available))
	copy(out, r.available)
	return out
}

// Sources 返回按固定顺序排列的全部小说源元数据。
func (r *Repository) Sources() []contract.NovelSourceMeta {
	out := make([]contract.NovelSourceMeta, len(r.available))
	for i, s := range r.available {
		out[i] = s.Meta()
	}
	return out
}

// Get 按源 ID 获取小说源适配器。
func (r *Repository) Get(id contract.NovelSourceID) (contract.NovelSourceAPI, bool) {
	api, ok := r.byID[id]
	return api, ok
}

// Resolve 按源 ID 获取小说源适配器，未找到时返回结构化 NOT_FOUND 错误。
func (r *Repository) Resolve(id contract.NovelSourceID) (contract.NovelSourceAPI, error) {
	api, ok := r.byID[id]
	if !ok {
		return nil, &contract.APIError{
			Code:      contract.ErrNotFound,
			Source:    string(id),
			Detail:    fmt.Sprintf("unknown novel source: %s", id),
			Retryable: false,
		}
	}
	return api, nil
}
