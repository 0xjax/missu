package contract

import "context"

type ComicSourceID string

const (
	ComicSourceCopy       ComicSourceID = "copy"
	ComicSourceWebtoons   ComicSourceID = "webtoons"
	ComicSourceDingManhua ComicSourceID = "dingmanhua"
	ComicSourceMyComic    ComicSourceID = "mycomic"
	ComicSourceKalam      ComicSourceID = "kalam"
	ComicSourceComix      ComicSourceID = "comix"
	ComicSourceAsura      ComicSourceID = "asura"
	ComicSourceLagoon     ComicSourceID = "lagoon"
	ComicSourceToonz      ComicSourceID = "toonz"
	ComicSourceManhwaDen  ComicSourceID = "manhwaden"
)

type ComicSourceMeta struct {
	ID             ComicSourceID `json:"id"`
	DisplayName    string        `json:"displayName"`
	BaseURL        string        `json:"baseUrl"`
	SupportsLatest bool          `json:"supportsLatest"`
}

// AllComicSources 保持 DESIGN.md 规定的十源固定展示顺序。
var AllComicSources = []ComicSourceMeta{
	{ID: ComicSourceCopy, DisplayName: "拷贝漫画", BaseURL: "https://www.mangacopy.com", SupportsLatest: true},
	{ID: ComicSourceWebtoons, DisplayName: "WEBTOON", BaseURL: "https://m.webtoons.com/en", SupportsLatest: true},
	{ID: ComicSourceDingManhua, DisplayName: "顶漫画", BaseURL: "https://www.dingmanhua.com", SupportsLatest: true},
	{ID: ComicSourceMyComic, DisplayName: "MyComic", BaseURL: "https://mycomic.com/cn", SupportsLatest: true},
	{ID: ComicSourceKalam, DisplayName: "卡拉漫画", BaseURL: "https://www.kalamhw.com", SupportsLatest: false},
	{ID: ComicSourceComix, DisplayName: "Comix", BaseURL: "https://comix.li", SupportsLatest: true},
	{ID: ComicSourceAsura, DisplayName: "Asura Scans", BaseURL: "https://asurascans.com", SupportsLatest: true},
	{ID: ComicSourceLagoon, DisplayName: "Lagoon Scans", BaseURL: "https://lagoonscans.com", SupportsLatest: true},
	{ID: ComicSourceToonz, DisplayName: "Toonz", BaseURL: "https://toonz.to", SupportsLatest: true},
	{ID: ComicSourceManhwaDen, DisplayName: "ManhwaDen", BaseURL: "https://www.manhwaden.com", SupportsLatest: true},
}

func ComicSourceByID(id ComicSourceID) (ComicSourceMeta, bool) {
	for _, s := range AllComicSources {
		if s.ID == id {
			return s, true
		}
	}
	return ComicSourceMeta{}, false
}

type ComicFeed string

const (
	ComicFeedPopular ComicFeed = "popular"
	ComicFeedLatest  ComicFeed = "latest"
)

type ComicImage struct {
	URL     string `json:"url"`
	Referer string `json:"referer,omitempty"`
}

type ComicSummary struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Cover       *ComicImage `json:"cover,omitempty"`
	Subtitle    string      `json:"subtitle,omitempty"`
	Tags        []string    `json:"tags,omitempty"`
	Description string      `json:"description,omitempty"`
	Badge       string      `json:"badge,omitempty"`
}

type ComicFilterOption struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ComicFilterGroup struct {
	ID       string              `json:"id"`
	Title    string              `json:"title"`
	Selected string              `json:"selected"`
	Options  []ComicFilterOption `json:"options"`
	Primary  bool                `json:"primary,omitempty"`
}

type ComicListPage struct {
	Items        []ComicSummary     `json:"items"`
	NextPage     *int               `json:"nextPage,omitempty"`
	FilterGroups []ComicFilterGroup `json:"filterGroups,omitempty"`
}

type ComicChapter struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ComicDetail struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Cover       *ComicImage    `json:"cover,omitempty"`
	Authors     []string       `json:"authors,omitempty"`
	Description string         `json:"description,omitempty"`
	Status      string         `json:"status,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	Chapters    []ComicChapter `json:"chapters,omitempty"`
}

type ComicSourceAPI interface {
	Meta() ComicSourceMeta
	GetComics(ctx context.Context, feed ComicFeed, page int, filters map[string]string) (*ComicListPage, error)
	Search(ctx context.Context, query string, page int) (*ComicListPage, error)
	GetDetail(ctx context.Context, id string) (*ComicDetail, error)
	GetChapterPages(ctx context.Context, mangaID, chapterID string) ([]ComicImage, error)
}
