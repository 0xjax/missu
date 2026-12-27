package contract

import "context"

type NovelSourceID string

const (
	NovelSourceBanshanren NovelSourceID = "banshanren"
	NovelSourceCool18     NovelSourceID = "cool18"
	NovelSourceAsura      NovelSourceID = "asura"
	NovelSourceIxdzs      NovelSourceID = "ixdzs"
	NovelSourceQb5        NovelSourceID = "qb5"
	NovelSourceCzbooks    NovelSourceID = "czbooks"
	NovelSourceShuku52    NovelSourceID = "52shuku"
)

type NovelSourceMeta struct {
	ID             NovelSourceID `json:"id"`
	DisplayName    string        `json:"displayName"`
	BaseURL        string        `json:"baseUrl"`
	SupportsSearch bool          `json:"supportsSearch"`
	SupportsFeeds  bool          `json:"supportsFeeds"`
}

// AllNovelSources 保持 DESIGN.md 规定的七源固定顺序。
var AllNovelSources = []NovelSourceMeta{
	{ID: NovelSourceBanshanren, DisplayName: "搬山人", BaseURL: "https://www.banshanren.com", SupportsSearch: true, SupportsFeeds: true},
	{ID: NovelSourceCool18, DisplayName: "禁忌书屋", BaseURL: "https://www.cool18.com/bbs4", SupportsSearch: true, SupportsFeeds: true},
	{ID: NovelSourceAsura, DisplayName: "Asura Novels", BaseURL: "https://asurascans.com/novels", SupportsSearch: true, SupportsFeeds: true},
	{ID: NovelSourceIxdzs, DisplayName: "爱下电子书", BaseURL: "https://ixdzs8.com", SupportsSearch: true, SupportsFeeds: true},
	{ID: NovelSourceQb5, DisplayName: "全本小说", BaseURL: "https://qb5.io", SupportsSearch: true, SupportsFeeds: false},
	{ID: NovelSourceCzbooks, DisplayName: "小说狂人", BaseURL: "https://czbooks.net", SupportsSearch: true, SupportsFeeds: true},
	{ID: NovelSourceShuku52, DisplayName: "52书库", BaseURL: "https://www.52shuku.net", SupportsSearch: true, SupportsFeeds: true},
}

func NovelSourceByID(id NovelSourceID) (NovelSourceMeta, bool) {
	for _, s := range AllNovelSources {
		if s.ID == id {
			return s, true
		}
	}
	return NovelSourceMeta{}, false
}

type NovelFeed string

const (
	NovelFeedPopular NovelFeed = "popular"
	NovelFeedLatest  NovelFeed = "latest"
)

type NovelImage struct {
	URL     string `json:"url"`
	Referer string `json:"referer,omitempty"`
}

type NovelSummary struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Cover       *NovelImage `json:"cover,omitempty"`
	Subtitle    string      `json:"subtitle,omitempty"`
	Tags        []string    `json:"tags,omitempty"`
	Description string      `json:"description,omitempty"`
	Badge       string      `json:"badge,omitempty"`
}

type NovelFilterOption struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type NovelFilterGroup struct {
	ID       string              `json:"id"`
	Title    string              `json:"title"`
	Selected string              `json:"selected"`
	Options  []NovelFilterOption `json:"options"`
}

type NovelListPage struct {
	Items        []NovelSummary     `json:"items"`
	NextPage     *int               `json:"nextPage,omitempty"`
	FilterGroups []NovelFilterGroup `json:"filterGroups,omitempty"`
}

type NovelChapter struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type NovelContentUnit string

const (
	NovelUnitChapters NovelContentUnit = "CHAPTERS"
	NovelUnitPages    NovelContentUnit = "PAGES"
)

type NovelDetail struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Cover       *NovelImage      `json:"cover,omitempty"`
	Authors     []string         `json:"authors,omitempty"`
	Description string           `json:"description,omitempty"`
	Status      string           `json:"status,omitempty"`
	Tags        []string         `json:"tags,omitempty"`
	Chapters    []NovelChapter   `json:"chapters,omitempty"`
	ContentUnit NovelContentUnit `json:"contentUnit"`
}

type NovelContent struct {
	Title      string   `json:"title"`
	Paragraphs []string `json:"paragraphs"`
}

type NovelSourceAPI interface {
	Meta() NovelSourceMeta
	GetNovels(ctx context.Context, feed NovelFeed, page int, filters map[string]string) (*NovelListPage, error)
	Search(ctx context.Context, query string, page int, filters map[string]string) (*NovelListPage, error)
	GetDetail(ctx context.Context, id string) (*NovelDetail, error)
	GetChapter(ctx context.Context, novelID, chapterID string) (*NovelContent, error)
}
