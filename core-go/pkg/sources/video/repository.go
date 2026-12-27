package video

import (
	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

// Repository 聚合全部非 MissAV 的多源视频接口（MissAV 由独立的 `pkg/sources/missav` 承载）。
type Repository struct {
	available []contract.VideoSourceAPI
	bySource  map[contract.VideoSourceID]contract.VideoSourceAPI
}

// NewRepositoryWithSources 使用自定义源列表构建视频仓库（按源 ID 去重并保留顺序）。
func NewRepositoryWithSources(sources []contract.VideoSourceAPI) *Repository {
	bySource := make(map[contract.VideoSourceID]contract.VideoSourceAPI, len(sources))
	available := make([]contract.VideoSourceAPI, 0, len(sources))
	for _, s := range sources {
		if s == nil {
			continue
		}
		id := s.Meta().ID
		if _, exists := bySource[id]; exists {
			continue
		}
		bySource[id] = s
		available = append(available, s)
	}
	return &Repository{
		available: available,
		bySource:  bySource,
	}
}

// NewRepository 构建全部 12 个非 MissAV 视频源（与 Android `VideoSources.kt` 完全同构）。
func NewRepository(client *netx.SourceHTTPClient) *Repository {
	if client == nil {
		client = netx.NewSourceHTTPClient(netx.SourceClientOptions{})
	}
	movieExclusions := []string{"动漫", "里番", "福利", "伦理", "理论", "写真", "成人", "解说"}
	animeExclusions := []string{"里番", "伦理", "福利"}

	return NewRepositoryWithSources([]contract.VideoSourceAPI{
		// L2-1：影视剧集
		NewMacCmsVideoAPI(mustMeta(contract.VideoSourceBaofeng), client, MacCmsOptions{
			ExcludedClassKeywords: movieExclusions,
		}),
		NewMacCmsVideoAPI(mustMeta(contract.VideoSourceLiangzi), client, MacCmsOptions{
			ExcludedClassKeywords: movieExclusions,
		}),
		NewMacCmsVideoAPI(mustMeta(contract.VideoSourceFeifan), client, MacCmsOptions{
			ExcludedClassKeywords: movieExclusions,
		}),
		NewMacCmsVideoAPI(mustMeta(contract.VideoSourceZY360), client, MacCmsOptions{
			ExcludedClassKeywords: movieExclusions,
		}),
		// L2-2：番剧动画（仅开放动漫类目，排除里番）
		NewMacCmsVideoAPI(mustMeta(contract.VideoSourceModuAnime), client, MacCmsOptions{
			AllowedClassIDs:       []string{"1", "2", "3", "4", "5"},
			ExcludedClassKeywords: animeExclusions,
		}),
		NewMacCmsVideoAPI(mustMeta(contract.VideoSourceZY360Anime), client, MacCmsOptions{
			AllowedClassIDs:       []string{"38", "39", "40"},
			ExcludedClassKeywords: animeExclusions,
		}),
		// L2-3：纪录与公开课
		NewCctvVideoAPI(client),
		NewNatureDocumentaryAPI(mustMeta(contract.VideoSourceCuratedDoc), client, "20"),
		NewNasaVideoAPI(client),
		NewTedVideoAPI(client),
		NewArchiveVideoAPI(client),
		// L2-4：成人影片（Hanime1；MissAV 由独立 missav.API 承载）
		NewHanime1VideoAPI(client),
	})
}

// Available 返回按注册顺序排列的全部可用视频源。
func (r *Repository) Available() []contract.VideoSourceAPI {
	out := make([]contract.VideoSourceAPI, len(r.available))
	copy(out, r.available)
	return out
}

// SourcesFor 返回指定大类下的所有可用视频源元信息。
func (r *Repository) SourcesFor(category contract.VideoCategory) []contract.VideoSourceMeta {
	out := make([]contract.VideoSourceMeta, 0, len(r.available))
	for _, s := range r.available {
		if m := s.Meta(); m.Category == category {
			out = append(out, m)
		}
	}
	return out
}

// Get 按源 ID 查找对应接口实例。
func (r *Repository) Get(source contract.VideoSourceID) (contract.VideoSourceAPI, bool) {
	api, ok := r.bySource[source]
	return api, ok
}
