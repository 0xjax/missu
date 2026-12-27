package contract

// LiteratureKind 对应诗文库 works.kind 字段。
type LiteratureKind string

const (
	LiteratureKindAll   LiteratureKind = ""
	LiteratureKindPoem  LiteratureKind = "POEM"
	LiteratureKindCi    LiteratureKind = "CI"
	LiteratureKindQu    LiteratureKind = "QU"
	LiteratureKindProse LiteratureKind = "PROSE"
	LiteratureKindBook  LiteratureKind = "BOOK"
)

// LiteratureSort 对应诗文排序维度。
type LiteratureSort string

const (
	LiteratureSortProminence LiteratureSort = "PROMINENCE"
	LiteratureSortTitle      LiteratureSort = "TITLE"
	LiteratureSortAuthor     LiteratureSort = "AUTHOR"
)

type LiteratureChapter struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type LiteratureWorkSummary struct {
	ID     string            `json:"id"`
	Kind   LiteratureKind    `json:"kind"`
	Title  string            `json:"title"`
	Author string            `json:"author"`
	Theme  map[string]string `json:"theme,omitempty"`
}

type LiteratureWork struct {
	ID           string              `json:"id"`
	Kind         LiteratureKind      `json:"kind"`
	Title        string              `json:"title"`
	Author       string              `json:"author"`
	Text         string              `json:"text"`
	Chapters     []LiteratureChapter `json:"chapters,omitempty"`
	Source       string              `json:"source,omitempty"`
	Prominence   int                 `json:"prominence"`
	Theme        map[string]string   `json:"theme,omitempty"`
	Notes        map[string][]string `json:"notes,omitempty"`
	Translation  map[string]string   `json:"translation,omitempty"`
	Appreciation map[string]string   `json:"appreciation,omitempty"`
}

type LiteraturePage struct {
	Items   []LiteratureWorkSummary `json:"items"`
	HasMore bool                    `json:"hasMore"`
	Offset  int                     `json:"offset"`
}

type LiteraturePackStatus struct {
	UsingFull        bool   `json:"usingFull"`
	CoreWorkCount    int    `json:"coreWorkCount"`
	FullWorkCount    int    `json:"fullWorkCount"`
	FullArchiveBytes int64  `json:"fullArchiveBytes"`
	FullDBBytes      int64  `json:"fullDbBytes"`
	Downloading      bool   `json:"downloading"`
	DownloadedBytes  int64  `json:"downloadedBytes"`
	TotalBytes       int64  `json:"totalBytes"`
	ActiveSHA256     string `json:"activeSha256,omitempty"`
}

type Article struct {
	ID         string   `json:"id"`
	Category   string   `json:"category"`
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Paragraphs []string `json:"paragraphs"`
}

// UsageCategory 对应 90 天前台使用统计分类。
type UsageCategory string

const (
	UsageLiterature UsageCategory = "LITERATURE"
	UsageNovels     UsageCategory = "NOVELS"
	UsageVideos     UsageCategory = "VIDEOS"
	UsageComics     UsageCategory = "COMICS"
	UsageOther      UsageCategory = "OTHER"
)

type UsageDayRecord struct {
	Date       string                  `json:"date"` // yyyy-MM-dd
	ByCategory map[UsageCategory]int64 `json:"byCategory"`
	TotalMs    int64                   `json:"totalMs"`
}

type UsageSummary struct {
	TodayTotalMs       int64                   `json:"todayTotalMs"`
	TodayByCategory    map[UsageCategory]int64 `json:"todayByCategory"`
	Last7DaysAvgMs     int64                   `json:"last7DaysAvgMs"`
	Last7Days          []UsageDayRecord        `json:"last7Days"`
	Last30Days         []UsageDayRecord        `json:"last30Days"`
	ContentActiveDays7 int                     `json:"contentActiveDays7"`
	ContentTotalMs7    int64                   `json:"contentTotalMs7"`
	DominantCategory7  UsageCategory           `json:"dominantCategory7,omitempty"`
}

type VideoHistoryEntry struct {
	ID           string `json:"id"`
	SourceID     string `json:"sourceId"`
	Title        string `json:"title"`
	ThumbnailURL string `json:"thumbnailUrl,omitempty"`
	Duration     string `json:"duration,omitempty"`
	PositionMs   int64  `json:"positionMs"`
	EpisodeID    string `json:"episodeId,omitempty"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type VideoFavoriteEntry struct {
	Source       string `json:"source"`
	VideoID      string `json:"videoId"`
	Title        string `json:"title"`
	CoverURL     string `json:"coverUrl,omitempty"`
	CoverReferer string `json:"coverReferer,omitempty"`
	Duration     string `json:"duration,omitempty"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type ComicFavoriteEntry struct {
	Source       string `json:"source"`
	MangaID      string `json:"mangaId"`
	Title        string `json:"title"`
	CoverURL     string `json:"coverUrl,omitempty"`
	CoverReferer string `json:"coverReferer,omitempty"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type ComicHistoryEntry struct {
	Source       string `json:"source"`
	MangaID      string `json:"mangaId"`
	Title        string `json:"title"`
	CoverURL     string `json:"coverUrl,omitempty"`
	CoverReferer string `json:"coverReferer,omitempty"`
	ChapterID    string `json:"chapterId"`
	ChapterTitle string `json:"chapterTitle"`
	Page         int    `json:"page"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type NovelFavoriteEntry struct {
	Source       string `json:"source"`
	NovelID      string `json:"novelId"`
	Title        string `json:"title"`
	CoverURL     string `json:"coverUrl,omitempty"`
	CoverReferer string `json:"coverReferer,omitempty"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type NovelHistoryEntry struct {
	Source       string `json:"source"`
	NovelID      string `json:"novelId"`
	Title        string `json:"title"`
	CoverURL     string `json:"coverUrl,omitempty"`
	CoverReferer string `json:"coverReferer,omitempty"`
	ChapterID    string `json:"chapterId"`
	ChapterTitle string `json:"chapterTitle"`
	Paragraph    int    `json:"paragraph"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type LiteratureHistoryEntry struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Author    string         `json:"author"`
	Kind      LiteratureKind `json:"kind"`
	UpdatedAt int64          `json:"updatedAt"`
}

type ListHistoryEntry struct {
	Title     string         `json:"title"`
	Query     VideoListQuery `json:"query"`
	UpdatedAt int64          `json:"updatedAt"`
	Pinned    bool           `json:"pinned"`
}

// DictEntry 用于 Asura 英文小说离线点词翻译（ECDICT SQLite）。
type DictEntry struct {
	Word        string `json:"word"`
	Phonetic    string `json:"phonetic,omitempty"`
	Translation string `json:"translation"`
	Definition  string `json:"definition,omitempty"`
	Exchange    string `json:"exchange,omitempty"`
}
