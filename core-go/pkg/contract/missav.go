package contract

// VideoListQuery 表示 MissAV 视频列表口径。
type VideoListQuery struct {
	Path   string          `json:"path"`
	Sort   VideoListSort   `json:"sort,omitempty"`
	Filter VideoListFilter `json:"filter,omitempty"`
}

func (q VideoListQuery) CacheKey() string {
	s := "-"
	if q.Sort != "" {
		s = string(q.Sort)
	}
	f := "-"
	if q.Filter != "" {
		f = string(q.Filter)
	}
	return q.Path + "|" + s + "|" + f
}

func (q VideoListQuery) SameSiteQuery(other VideoListQuery) bool {
	return ContentPath(q.Path) == ContentPath(other.Path) && q.Sort == other.Sort && q.Filter == other.Filter
}

type VideoSummary struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	PageURL      string   `json:"pageUrl"`
	ThumbnailURL string   `json:"thumbnailUrl,omitempty"`
	PreviewURL   string   `json:"previewUrl,omitempty"`
	Duration     string   `json:"duration,omitempty"`
	Badges       []string `json:"badges,omitempty"`
}

type HomeSection struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Videos   []VideoSummary `json:"videos"`
	MorePath string         `json:"morePath,omitempty"`
}

type AccountUser struct {
	Email    string `json:"email"`
	Username string `json:"username,omitempty"`
}

type VideoList struct {
	Videos   []VideoSummary `json:"videos"`
	NextPage *int           `json:"nextPage,omitempty"`
	Sort     VideoListSort  `json:"sort,omitempty"`
}

type DetailInfoValue struct {
	Text string `json:"text"`
	Path string `json:"path,omitempty"`
}

type DetailInfoRow struct {
	Label  string            `json:"label"`
	Values []DetailInfoValue `json:"values"`
}

type SeekPreviewSpec struct {
	FrameCount  int      `json:"frameCount"`
	FrameWidth  int      `json:"frameWidth"`
	FrameHeight int      `json:"frameHeight"`
	Columns     int      `json:"columns"`
	Rows        int      `json:"rows"`
	SpriteURLs  []string `json:"spriteUrls"`
}

type SeekPreviewFrame struct {
	URL string `json:"url"`
	X   int    `json:"x"`
	Y   int    `json:"y"`
}

func (s *SeekPreviewSpec) FrameAt(positionMs, durationMs int64) *SeekPreviewFrame {
	if s == nil || durationMs <= 0 || s.FrameCount <= 0 || s.Columns <= 0 || s.Rows <= 0 {
		return nil
	}
	pos := positionMs
	if pos < 0 {
		pos = 0
	} else if pos > durationMs {
		pos = durationMs
	}
	idx := int(pos * int64(s.FrameCount) / durationMs)
	if idx < 0 {
		idx = 0
	} else if idx >= s.FrameCount {
		idx = s.FrameCount - 1
	}
	perSprite := s.Columns * s.Rows
	spriteIdx := idx / perSprite
	if spriteIdx < 0 || spriteIdx >= len(s.SpriteURLs) {
		return nil
	}
	localIdx := idx % perSprite
	return &SeekPreviewFrame{
		URL: s.SpriteURLs[spriteIdx],
		X:   (localIdx % s.Columns) * s.FrameWidth,
		Y:   (localIdx / s.Columns) * s.FrameHeight,
	}
}

type VideoDetail struct {
	ID           string           `json:"id"`
	Title        string           `json:"title"`
	PageURL      string           `json:"pageUrl"`
	ThumbnailURL string           `json:"thumbnailUrl,omitempty"`
	Duration     string           `json:"duration,omitempty"`
	Description  string           `json:"description,omitempty"`
	ReleaseDate  string           `json:"releaseDate,omitempty"`
	Actors       []string         `json:"actors,omitempty"`
	PlaybackURL  string           `json:"playbackUrl,omitempty"`
	SeekPreview  *SeekPreviewSpec `json:"seekPreview,omitempty"`
	InternalID   string           `json:"internalId,omitempty"`
	Saved        bool             `json:"saved"`
	Info         []DetailInfoRow  `json:"info,omitempty"`
}

type DirectoryItem struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	CountText string `json:"countText,omitempty"`
	DebutText string `json:"debutText,omitempty"`
	ImageURL  string `json:"imageUrl,omitempty"`
}

type DirectoryList struct {
	Items    []DirectoryItem `json:"items"`
	NextPage *int            `json:"nextPage,omitempty"`
}

type PlaylistSummary struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Name       string `json:"name"`
	Visibility string `json:"visibility,omitempty"`
	Owner      string `json:"owner,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

type PlaylistDetail struct {
	Name   string         `json:"name"`
	Videos []VideoSummary `json:"videos"`
}

type VideoPlaylist struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Added bool   `json:"added"`
}

type NavGroup struct {
	Title string    `json:"title"`
	Items []NavItem `json:"items"`
}

type NavItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type PlaylistEditForm struct {
	Token       string `json:"token"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Public      bool   `json:"public"`
	DeleteURL   string `json:"deleteUrl,omitempty"`
	DeleteToken string `json:"deleteToken,omitempty"`
}
