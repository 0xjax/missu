package contract

import "context"

type VideoCategory string

const (
	VideoCategoryMoviesTV        VideoCategory = "movies_tv"
	VideoCategoryAnime           VideoCategory = "anime"
	VideoCategoryDocumentaryOpen VideoCategory = "documentary_open"
	VideoCategoryAdult           VideoCategory = "adult"
)

type VideoSourceID string

const (
	VideoSourceBaofeng    VideoSourceID = "baofeng"
	VideoSourceLiangzi    VideoSourceID = "liangzi"
	VideoSourceFeifan     VideoSourceID = "feifan"
	VideoSourceZY360      VideoSourceID = "zy360"
	VideoSourceModuAnime  VideoSourceID = "modu_anime"
	VideoSourceZY360Anime VideoSourceID = "zy360_anime"
	VideoSourceCCTVDoc    VideoSourceID = "cctv_doc"
	VideoSourceCuratedDoc VideoSourceID = "curated_doc"
	VideoSourceNASADoc    VideoSourceID = "nasa_doc"
	VideoSourceTED        VideoSourceID = "ted"
	VideoSourceArchiveDoc VideoSourceID = "archive_doc"
	VideoSourceMissAV     VideoSourceID = "missav"
	VideoSourceHanime1    VideoSourceID = "hanime1"
)

type VideoSourceMeta struct {
	ID                   VideoSourceID `json:"id"`
	DisplayName          string        `json:"displayName"`
	Category             VideoCategory `json:"category"`
	BaseURL              string        `json:"baseUrl"`
	SupportsSearch       bool          `json:"supportsSearch"`
	SupportsEpisodes     bool          `json:"supportsEpisodes"`
	SupportsDirectories  bool          `json:"supportsDirectories"`
	SupportsAccount      bool          `json:"supportsAccount"`
	SupportsHoverPreview bool          `json:"supportsHoverPreview"`
	SupportsSeekPreview  bool          `json:"supportsSeekPreview"`
}

var AllVideoSources = []VideoSourceMeta{
	{ID: VideoSourceBaofeng, DisplayName: "暴风资源", Category: VideoCategoryMoviesTV, BaseURL: "https://bfzyapi.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceLiangzi, DisplayName: "量子资源", Category: VideoCategoryMoviesTV, BaseURL: "https://cj.lziapi.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceFeifan, DisplayName: "非凡资源", Category: VideoCategoryMoviesTV, BaseURL: "https://cj.ffzyapi.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceZY360, DisplayName: "360资源", Category: VideoCategoryMoviesTV, BaseURL: "https://360zy.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceModuAnime, DisplayName: "魔都动漫", Category: VideoCategoryAnime, BaseURL: "https://www.mdzyapi.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceZY360Anime, DisplayName: "360动漫", Category: VideoCategoryAnime, BaseURL: "https://360zy.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceCCTVDoc, DisplayName: "央视纪录与科教", Category: VideoCategoryDocumentaryOpen, BaseURL: "https://api.cntv.cn", SupportsSearch: true},
	{ID: VideoSourceCuratedDoc, DisplayName: "精选纪录片", Category: VideoCategoryDocumentaryOpen, BaseURL: "https://cj.lziapi.com/api.php/provide/vod/", SupportsSearch: true, SupportsEpisodes: true},
	{ID: VideoSourceNASADoc, DisplayName: "NASA 地球与深空", Category: VideoCategoryDocumentaryOpen, BaseURL: "https://images-api.nasa.gov", SupportsSearch: true},
	{ID: VideoSourceTED, DisplayName: "TED Talks", Category: VideoCategoryDocumentaryOpen, BaseURL: "https://www.ted.com", SupportsSearch: true},
	{ID: VideoSourceArchiveDoc, DisplayName: "Internet Archive", Category: VideoCategoryDocumentaryOpen, BaseURL: "https://archive.org", SupportsSearch: true},
	{ID: VideoSourceMissAV, DisplayName: "MissAV", Category: VideoCategoryAdult, BaseURL: "https://missav.ws", SupportsSearch: true, SupportsDirectories: true, SupportsAccount: true, SupportsHoverPreview: true, SupportsSeekPreview: true},
	{ID: VideoSourceHanime1, DisplayName: "Hanime1", Category: VideoCategoryAdult, BaseURL: "https://hanime1.me", SupportsSearch: true, SupportsEpisodes: true},
}

func VideoSourceByID(id VideoSourceID) (VideoSourceMeta, bool) {
	for _, s := range AllVideoSources {
		if s.ID == id {
			return s, true
		}
	}
	return VideoSourceMeta{}, false
}

func VideoSourcesForCategory(cat VideoCategory) []VideoSourceMeta {
	out := make([]VideoSourceMeta, 0, 6)
	for _, s := range AllVideoSources {
		if s.Category == cat {
			out = append(out, s)
		}
	}
	return out
}

type VideoFilterOption struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type VideoFilterGroup struct {
	ID       string              `json:"id"`
	Title    string              `json:"title"`
	Selected string              `json:"selected"`
	Options  []VideoFilterOption `json:"options"`
	Primary  bool                `json:"primary,omitempty"`
}

type VideoCardAspect string

const (
	AspectLandscape16x9 VideoCardAspect = "LANDSCAPE_16_9"
	AspectPoster2x3     VideoCardAspect = "POSTER_2_3"
)

type VideoCardItem struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	CoverURL     string `json:"coverUrl,omitempty"`
	CoverReferer string `json:"coverReferer,omitempty"`
	Badge        string `json:"badge,omitempty"`
	Duration     string `json:"duration,omitempty"`
	Subtitle     string `json:"subtitle,omitempty"`
}

type VideoSourcePage struct {
	Items        []VideoCardItem    `json:"items"`
	NextPage     *int               `json:"nextPage,omitempty"`
	FilterGroups []VideoFilterGroup `json:"filterGroups,omitempty"`
	CardAspect   VideoCardAspect    `json:"cardAspect"`
}

type VideoEpisode struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	PlaybackURL       string `json:"playbackUrl,omitempty"`
	IsStandaloneVideo bool   `json:"isStandaloneVideo,omitempty"`
}

type VideoQualityOption struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type VideoPlayback struct {
	URL       string               `json:"url"`
	Referer   string               `json:"referer,omitempty"`
	Qualities []VideoQualityOption `json:"qualities,omitempty"`
}

type MetadataPair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type VideoSourceDetail struct {
	Source       VideoSourceID  `json:"source"`
	ID           string         `json:"id"`
	Title        string         `json:"title"`
	CoverURL     string         `json:"coverUrl,omitempty"`
	CoverReferer string         `json:"coverReferer,omitempty"`
	Duration     string         `json:"duration,omitempty"`
	Publisher    string         `json:"publisher,omitempty"`
	Description  string         `json:"description,omitempty"`
	Tags         []string       `json:"tags,omitempty"`
	Metadata     []MetadataPair `json:"metadata,omitempty"`
	Episodes     []VideoEpisode `json:"episodes,omitempty"`
	Playback     *VideoPlayback `json:"playback,omitempty"`
}

type VideoSourceAPI interface {
	Meta() VideoSourceMeta
	GetVideos(ctx context.Context, page int, filters map[string]string) (*VideoSourcePage, error)
	Search(ctx context.Context, query string, page int, filters map[string]string) (*VideoSourcePage, error)
	SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*VideoSourcePage, error)
	GetDetail(ctx context.Context, id string) (*VideoSourceDetail, error)
	ResolveEpisode(ctx context.Context, videoID string, ep VideoEpisode) (*VideoPlayback, error)
}
