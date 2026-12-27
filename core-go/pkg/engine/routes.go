package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/server"
	"app.missu/core/pkg/store"
	"app.missu/core/pkg/syncdata"
)

const (
	usageDateFormat  = "2006-01-02"
	maxSyncBodyBytes = 16 << 20
)

func (e *Engine) registerRoutes() {
	if e.Proxy != nil {
		e.Server.MountProxy(e.Proxy)
	}
	e.registerMissavRoutes()
	e.registerVideoRoutes()
	e.registerComicRoutes()
	e.registerNovelRoutes()
	e.registerOfflineRoutes()
	e.registerStoreRoutes()
	e.registerSyncRoutes()
}

// --- MissAV (/api/missav/*) ---

func (e *Engine) registerMissavRoutes() {
	e.Server.HandleAPI("GET /api/missav/home", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return e.Missav.GetHome(r.Context())
	})

	e.Server.HandleAPI("GET /api/missav/nav", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return e.Missav.GetNavGroups(r.Context())
	})

	e.Server.HandleAPI("GET /api/missav/videos", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		path := strings.TrimSpace(q.Get("path"))
		if path == "" {
			path = "/"
		}
		page := parsePageParam(q.Get("page"))
		sortParam := contract.VideoListSort(strings.TrimSpace(q.Get("sort")))
		filterParam := strings.TrimSpace(q.Get("filter"))
		if filterParam == "" {
			filterParam = strings.TrimSpace(q.Get("filters"))
		}
		return e.Missav.GetVideos(r.Context(), path, page, sortParam, contract.VideoListFilter(filterParam))
	})

	e.Server.HandleAPI("GET /api/missav/search", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		keyword := strings.TrimSpace(q.Get("q"))
		if keyword == "" {
			return nil, invalidArg("q is required")
		}
		page := parsePageParam(q.Get("page"))
		sortParam := contract.VideoListSort(strings.TrimSpace(q.Get("sort")))
		filterParam := strings.TrimSpace(q.Get("filter"))
		if filterParam == "" {
			filterParam = strings.TrimSpace(q.Get("filters"))
		}
		return e.Missav.SearchVideos(r.Context(), keyword, page, sortParam, contract.VideoListFilter(filterParam))
	})

	e.Server.HandleAPI("GET /api/missav/detail/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		return e.Missav.GetVideoDetail(r.Context(), id)
	})

	e.Server.HandleAPI("GET /api/missav/directory", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		kind := strings.Trim(strings.TrimSpace(q.Get("path")), "/")
		if kind == "" {
			return nil, invalidArg("path is required")
		}
		page := parsePageParam(q.Get("page"))
		sortParam := strings.TrimSpace(q.Get("sort"))
		return e.Missav.GetDirectory(r.Context(), kind, page, sortParam)
	})

	e.Server.HandleAPI("GET /api/missav/actresses", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		page := parsePageParam(q.Get("page"))
		sortParam := strings.TrimSpace(q.Get("sort"))
		filters := make(map[string]string, 4)
		for _, key := range []string{"height", "cup", "age", "debut"} {
			if val := strings.TrimSpace(q.Get(key)); val != "" {
				filters[key] = val
			}
		}
		return e.Missav.GetActresses(r.Context(), page, sortParam, filters)
	})

	e.Server.HandleAPI("GET /api/missav/actresses/ranking", func(w http.ResponseWriter, r *http.Request) (any, error) {
		page := parsePageParam(r.URL.Query().Get("page"))
		return e.Missav.GetActressRanking(r.Context(), page)
	})

	e.Server.HandleAPI("POST /api/missav/login", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
			Remember bool   `json:"remember"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		req.Email = strings.TrimSpace(req.Email)
		if req.Email == "" || req.Password == "" {
			return nil, invalidArg("email and password are required")
		}
		user, err := e.Missav.Login(r.Context(), req.Email, req.Password)
		if err != nil {
			return nil, err
		}
		if req.Remember && e.credentials != nil {
			_ = e.credentials.Save(contract.Credentials{
				Email:    req.Email,
				Password: req.Password,
			})
		}
		if e.Store != nil && user != nil {
			_ = e.Store.SetProfile(*user)
		}
		return user, nil
	})

	e.Server.HandleAPI("POST /api/missav/logout", func(w http.ResponseWriter, r *http.Request) (any, error) {
		e.Missav.Logout(r.Context())
		if e.Coordinator != nil {
			e.Coordinator.ClearLeases()
		}
		if e.credentials != nil {
			_ = e.credentials.Clear()
		}
		if e.Store != nil {
			_ = e.Store.ClearProfile()
		}
		return map[string]bool{"loggedOut": true}, nil
	})

	e.Server.HandleAPI("POST /api/missav/relogin", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ok := e.Missav.ReloginWithRemembered(r.Context())
		return map[string]bool{"authenticated": ok}, nil
	})

	e.Server.HandleAPI("GET /api/missav/session", func(w http.ResponseWriter, r *http.Request) (any, error) {
		valid := e.Missav.CheckSession(r.Context())
		var user *contract.AccountUser
		if e.Store != nil {
			if p, err := e.Store.GetProfile(); err == nil {
				user = p
			}
		}
		return struct {
			Authenticated bool                  `json:"authenticated"`
			User          *contract.AccountUser `json:"user,omitempty"`
		}{
			Authenticated: valid,
			User:          user,
		}, nil
	})

	e.Server.HandleAPI("GET /api/missav/saved", func(w http.ResponseWriter, r *http.Request) (any, error) {
		page := parsePageParam(r.URL.Query().Get("page"))
		return e.Missav.GetSaved(r.Context(), page)
	})

	e.Server.HandleAPI("GET /api/missav/items/{internalId}/saved", func(w http.ResponseWriter, r *http.Request) (any, error) {
		internalID := strings.TrimSpace(r.PathValue("internalId"))
		if internalID == "" {
			return nil, invalidArg("internalId is required")
		}
		saved, err := e.Missav.IsSaved(r.Context(), internalID)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"saved": saved}, nil
	})

	e.Server.HandleAPI("POST /api/missav/items/{internalId}/saved", func(w http.ResponseWriter, r *http.Request) (any, error) {
		internalID := strings.TrimSpace(r.PathValue("internalId"))
		if internalID == "" {
			return nil, invalidArg("internalId is required")
		}
		var req struct {
			Saved bool `json:"saved"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		if err := e.Missav.SetSaved(r.Context(), internalID, req.Saved); err != nil {
			return nil, err
		}
		return map[string]bool{"saved": req.Saved}, nil
	})

	e.Server.HandleAPI("GET /api/missav/playlists", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return e.Missav.GetPlaylists(r.Context())
	})

	e.Server.HandleAPI("POST /api/missav/playlists", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Name        string  `json:"name"`
			IsPublic    bool    `json:"isPublic"`
			Public      *bool   `json:"public"`
			Description *string `json:"description"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			return nil, invalidArg("name is required")
		}
		isPublic := req.IsPublic
		if req.Public != nil {
			isPublic = *req.Public
		}
		if err := e.Missav.CreatePlaylist(r.Context(), name, isPublic, req.Description); err != nil {
			return nil, err
		}
		return map[string]bool{"created": true}, nil
	})

	e.Server.HandleAPI("GET /api/missav/playlists/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		return e.Missav.GetPlaylistDetail(r.Context(), id)
	})

	e.Server.HandleAPI("GET /api/missav/playlists/{id}/edit", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		page, err := e.Missav.GetPlaylistEdit(r.Context(), id)
		if err != nil {
			return nil, err
		}
		return page.ToContract(), nil
	})

	e.Server.HandleAPI("PUT /api/missav/playlists/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		var req struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			IsPublic    bool   `json:"isPublic"`
			Public      *bool  `json:"public"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			return nil, invalidArg("name is required")
		}
		isPublic := req.IsPublic
		if req.Public != nil {
			isPublic = *req.Public
		}
		if err := e.Missav.UpdatePlaylist(r.Context(), id, name, req.Description, isPublic); err != nil {
			return nil, err
		}
		return map[string]bool{"updated": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/missav/playlists/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		if err := e.Missav.DeletePlaylist(r.Context(), id); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/missav/playlists/{id}/items/{videoId}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.PathValue("id"))
		videoID := strings.TrimSpace(r.PathValue("videoId"))
		if id == "" || videoID == "" {
			return nil, invalidArg("id and videoId are required")
		}
		if err := e.Missav.RemovePlaylistItem(r.Context(), id, videoID); err != nil {
			return nil, err
		}
		return map[string]bool{"removed": true}, nil
	})

	e.Server.HandleAPI("GET /api/missav/video-playlists/{dvdId}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		dvdID := strings.TrimSpace(r.PathValue("dvdId"))
		if dvdID == "" {
			return nil, invalidArg("dvdId is required")
		}
		return e.Missav.GetVideoPlaylists(r.Context(), dvdID)
	})

	e.Server.HandleAPI("POST /api/missav/video-playlists/membership", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			DVDID string `json:"dvdId"`
			Key   string `json:"key"`
			Add   *bool  `json:"add"`
			Added *bool  `json:"added"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		req.DVDID = strings.TrimSpace(req.DVDID)
		req.Key = strings.TrimSpace(req.Key)
		if req.DVDID == "" || req.Key == "" {
			return nil, invalidArg("dvdId and key are required")
		}
		add := false
		if req.Add != nil {
			add = *req.Add
		} else if req.Added != nil {
			add = *req.Added
		}
		if err := e.Missav.SetPlaylistMembership(r.Context(), req.DVDID, req.Key, add); err != nil {
			return nil, err
		}
		return map[string]any{
			"dvdId": req.DVDID,
			"key":   req.Key,
			"added": add,
		}, nil
	})
}

// --- Videos (/api/video/*) ---

func (e *Engine) registerVideoRoutes() {
	e.Server.HandleAPI("GET /api/video/sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		category := contract.VideoCategory(strings.TrimSpace(r.URL.Query().Get("category")))
		out := make([]contract.VideoSourceMeta, 0, len(contract.AllVideoSources))
		for _, meta := range contract.AllVideoSources {
			if category != "" && meta.Category != category {
				continue
			}
			if meta.ID == contract.VideoSourceMissAV {
				if e.Missav != nil {
					out = append(out, meta)
				}
				continue
			}
			if _, ok := e.Videos.Get(meta.ID); ok {
				out = append(out, meta)
			}
		}
		return out, nil
	})

	e.Server.HandleAPI("GET /api/video/{source}/list", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveVideoSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		page := parsePageParam(q.Get("page"))
		filters := extractExtraFilters(q, "page")
		return api.GetVideos(r.Context(), page, filters)
	})

	e.Server.HandleAPI("GET /api/video/{source}/search", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveVideoSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		keyword := strings.TrimSpace(q.Get("q"))
		if keyword == "" {
			return nil, invalidArg("q is required")
		}
		page := parsePageParam(q.Get("page"))
		filters := extractExtraFilters(q, "q", "page")
		return api.Search(r.Context(), keyword, page, filters)
	})

	e.Server.HandleAPI("GET /api/video/{source}/tag", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveVideoSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		tag := strings.TrimSpace(q.Get("tag"))
		if tag == "" {
			return nil, invalidArg("tag is required")
		}
		page := parsePageParam(q.Get("page"))
		filters := extractExtraFilters(q, "tag", "page")
		return api.SearchTag(r.Context(), tag, page, filters)
	})

	e.Server.HandleAPI("GET /api/video/{source}/detail", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveVideoSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		return api.GetDetail(r.Context(), id)
	})

	e.Server.HandleAPI("POST /api/video/{source}/resolve-episode", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveVideoSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		var req struct {
			VideoID           string                 `json:"videoId"`
			Episode           *contract.VideoEpisode `json:"episode"`
			ID                string                 `json:"id"`
			Title             string                 `json:"title"`
			PlaybackURL       string                 `json:"playbackUrl"`
			IsStandaloneVideo bool                   `json:"isStandaloneVideo"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		var ep contract.VideoEpisode
		if req.Episode != nil {
			ep = *req.Episode
		} else {
			ep = contract.VideoEpisode{
				ID:                req.ID,
				Title:             req.Title,
				PlaybackURL:       req.PlaybackURL,
				IsStandaloneVideo: req.IsStandaloneVideo,
			}
		}
		if strings.TrimSpace(ep.ID) == "" && strings.TrimSpace(ep.PlaybackURL) == "" {
			return nil, invalidArg("episode id or playbackUrl is required")
		}
		return api.ResolveEpisode(r.Context(), strings.TrimSpace(req.VideoID), ep)
	})
}

func (e *Engine) resolveVideoSource(raw string) (contract.VideoSourceAPI, error) {
	id := contract.VideoSourceID(strings.TrimSpace(raw))
	api, ok := e.Videos.Get(id)
	if !ok {
		return nil, notFound(string(id), "unknown video source: "+string(id))
	}
	return api, nil
}

// --- Comics (/api/comic/*) ---

func (e *Engine) registerComicRoutes() {
	e.Server.HandleAPI("GET /api/comic/sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return e.Comics.Metas(), nil
	})

	e.Server.HandleAPI("GET /api/comic/{source}/list", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveComicSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		feed := contract.ComicFeed(strings.TrimSpace(q.Get("feed")))
		if feed == "" {
			feed = contract.ComicFeedPopular
		}
		page := parsePageParam(q.Get("page"))
		filters := extractExtraFilters(q, "feed", "page")
		return api.GetComics(r.Context(), feed, page, filters)
	})

	e.Server.HandleAPI("GET /api/comic/{source}/search", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveComicSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		keyword := strings.TrimSpace(q.Get("q"))
		if keyword == "" {
			return nil, invalidArg("q is required")
		}
		page := parsePageParam(q.Get("page"))
		return api.Search(r.Context(), keyword, page)
	})

	e.Server.HandleAPI("GET /api/comic/{source}/detail", func(w http.ResponseWriter, r *http.Request) (any, error) {
		sourceID := contract.ComicSourceID(strings.TrimSpace(r.PathValue("source")))
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		return e.Comics.GetDetail(r.Context(), sourceID, id)
	})

	e.Server.HandleAPI("GET /api/comic/{source}/pages", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.resolveComicSource(r.PathValue("source"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		mangaID := strings.TrimSpace(q.Get("mangaId"))
		chapterID := strings.TrimSpace(q.Get("chapterId"))
		if mangaID == "" || chapterID == "" {
			return nil, invalidArg("mangaId and chapterId are required")
		}
		return api.GetChapterPages(r.Context(), mangaID, chapterID)
	})
}

func (e *Engine) resolveComicSource(raw string) (contract.ComicSourceAPI, error) {
	id := contract.ComicSourceID(strings.TrimSpace(raw))
	api, ok := e.Comics.Get(id)
	if !ok {
		return nil, notFound(string(id), "unknown comic source: "+string(id))
	}
	return api, nil
}

// --- Novels (/api/novel/*) ---

func (e *Engine) registerNovelRoutes() {
	e.Server.HandleAPI("GET /api/novel/sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return e.Novels.Sources(), nil
	})

	e.Server.HandleAPI("GET /api/novel/{source}/list", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.Novels.Resolve(contract.NovelSourceID(strings.TrimSpace(r.PathValue("source"))))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		feed := contract.NovelFeed(strings.TrimSpace(q.Get("feed")))
		if feed == "" {
			feed = contract.NovelFeedPopular
		}
		page := parsePageParam(q.Get("page"))
		filters := extractExtraFilters(q, "feed", "page")
		return api.GetNovels(r.Context(), feed, page, filters)
	})

	e.Server.HandleAPI("GET /api/novel/{source}/search", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.Novels.Resolve(contract.NovelSourceID(strings.TrimSpace(r.PathValue("source"))))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		keyword := strings.TrimSpace(q.Get("q"))
		if keyword == "" {
			return nil, invalidArg("q is required")
		}
		page := parsePageParam(q.Get("page"))
		filters := extractExtraFilters(q, "q", "page")
		return api.Search(r.Context(), keyword, page, filters)
	})

	e.Server.HandleAPI("GET /api/novel/{source}/detail", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.Novels.Resolve(contract.NovelSourceID(strings.TrimSpace(r.PathValue("source"))))
		if err != nil {
			return nil, err
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		return api.GetDetail(r.Context(), id)
	})

	e.Server.HandleAPI("GET /api/novel/{source}/chapter", func(w http.ResponseWriter, r *http.Request) (any, error) {
		api, err := e.Novels.Resolve(contract.NovelSourceID(strings.TrimSpace(r.PathValue("source"))))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		novelID := strings.TrimSpace(q.Get("novelId"))
		chapterID := strings.TrimSpace(q.Get("chapterId"))
		if novelID == "" || chapterID == "" {
			return nil, invalidArg("novelId and chapterId are required")
		}
		return api.GetChapter(r.Context(), novelID, chapterID)
	})
}

// --- Offline Literature, Articles & ECDICT (/api/literature/*, /api/articles/*, /api/dict/*) ---

func (e *Engine) registerOfflineRoutes() {
	e.Server.HandleAPI("GET /api/literature/list", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Literature == nil {
			return nil, unsupported("literature database not loaded")
		}
		q := r.URL.Query()
		rawKind := strings.ToUpper(strings.TrimSpace(q.Get("kind")))
		kind := contract.LiteratureKindAll
		if rawKind != "" && rawKind != "ALL" {
			kind = contract.LiteratureKind(rawKind)
		}
		sortBy := contract.LiteratureSort(strings.ToUpper(strings.TrimSpace(q.Get("sort"))))
		query := q.Get("q")
		favoritesOnly := parseBoolParam(q.Get("favoritesOnly"))

		var favIDs []string
		if favoritesOnly && e.Store != nil {
			var err error
			favIDs, err = e.Store.ListLiteratureFavorites()
			if err != nil {
				return nil, internalErr(err)
			}
		}

		offset := parseIntParam(q.Get("offset"), 0)
		limit := parseIntParam(q.Get("limit"), 50)

		page, err := e.Literature.List(r.Context(), kind, sortBy, query, favIDs, favoritesOnly, offset, limit)
		if err != nil {
			return nil, internalErr(err)
		}
		return page, nil
	})

	e.Server.HandleAPI("GET /api/literature/work", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Literature == nil {
			return nil, unsupported("literature database not loaded")
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		work, err := e.Literature.GetByID(r.Context(), id)
		if err != nil {
			return nil, internalErr(err)
		}
		if work == nil {
			return nil, notFound("literature", "work not found: "+id)
		}
		return work, nil
	})

	e.Server.HandleAPI("GET /api/literature/pack/status", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.PackManager != nil {
			return e.PackManager.Status(), nil
		}
		st := contract.LiteraturePackStatus{}
		if e.Literature != nil {
			if n, err := e.Literature.Count(r.Context()); err == nil {
				st.CoreWorkCount = n
			}
		}
		return st, nil
	})

	e.Server.HandleAPI("POST /api/literature/pack/download", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.PackManager == nil {
			return nil, unsupported("literature pack manager not configured")
		}
		st := e.PackManager.Status()
		if !st.Downloading {
			go func() {
				_ = e.PackManager.DownloadFull(e.packCtx, nil)
			}()
		}
		return e.PackManager.Status(), nil
	})

	e.Server.HandleAPI("POST /api/literature/pack/cancel", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.PackManager == nil {
			return nil, unsupported("literature pack manager not configured")
		}
		e.PackManager.CancelDownload()
		return e.PackManager.Status(), nil
	})

	e.Server.HandleAPI("DELETE /api/literature/pack/full", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.PackManager == nil {
			return nil, unsupported("literature pack manager not configured")
		}
		if err := e.PackManager.DeleteFull(r.Context()); err != nil {
			return nil, internalErr(err)
		}
		return e.PackManager.Status(), nil
	})

	e.Server.HandleAPI("GET /api/articles", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Articles == nil {
			return []contract.Article{}, nil
		}
		return e.Articles.List(), nil
	})

	e.Server.HandleAPI("GET /api/articles/next", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Articles == nil {
			return nil, notFound("articles", "no articles available")
		}
		q := r.URL.Query()
		currentID := strings.TrimSpace(q.Get("currentId"))
		recent := parseCSVParams(q["recent"])
		next := e.Articles.SelectNext(currentID, recent, nil)
		if next == nil {
			return nil, notFound("articles", "no articles available")
		}
		return next, nil
	})

	e.Server.HandleAPI("GET /api/dict/lookup", func(w http.ResponseWriter, r *http.Request) (any, error) {
		word := strings.TrimSpace(r.URL.Query().Get("word"))
		if word == "" {
			return nil, invalidArg("word is required")
		}
		if e.Dict == nil {
			return nil, notFound("dict", "dictionary not initialized")
		}
		entry, ok := e.Dict.Lookup(word)
		if !ok || entry == nil {
			return nil, notFound("dict", "word not found: "+word)
		}
		return entry, nil
	})
}

// --- Unified Store (/api/store/*) ---

func (e *Engine) registerStoreRoutes() {
	// Video history
	e.Server.HandleAPI("GET /api/store/video/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		if id := strings.TrimSpace(q.Get("id")); id != "" {
			entry, found, err := e.Store.GetVideoHistory(strings.TrimSpace(q.Get("source")), id)
			if err != nil {
				return nil, internalErr(err)
			}
			if !found {
				return nil, notFound("store", "video history not found")
			}
			return entry, nil
		}
		limit := parseIntParam(q.Get("limit"), store.MaxVideoHistory)
		items, err := e.Store.ListVideoHistory(limit)
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/video/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.VideoHistoryEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.ID) == "" {
			return nil, invalidArg("id is required")
		}
		if err := e.Store.RecordVideoHistory(entry); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/video/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := e.Store.ClearVideoHistory(); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// Video favorites
	e.Server.HandleAPI("GET /api/store/video/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		videoID := strings.TrimSpace(q.Get("videoId"))
		if source != "" && videoID != "" {
			fav, err := e.Store.IsVideoFavorite(source, videoID)
			if err != nil {
				return nil, internalErr(err)
			}
			return map[string]bool{"favorite": fav}, nil
		}
		items, err := e.Store.ListVideoFavorites()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/video/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.VideoFavoriteEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.Source) == "" || strings.TrimSpace(entry.VideoID) == "" {
			return nil, invalidArg("source and videoId are required")
		}
		fav, err := e.Store.ToggleVideoFavorite(entry)
		if err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"favorite": fav}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/video/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		videoID := strings.TrimSpace(q.Get("videoId"))
		if source == "" || videoID == "" {
			return nil, invalidArg("source and videoId are required")
		}
		if err := e.Store.RemoveVideoFavorite(source, videoID); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"deleted": true}, nil
	})

	// Comic favorites
	e.Server.HandleAPI("GET /api/store/comic/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		mangaID := strings.TrimSpace(q.Get("mangaId"))
		if source != "" && mangaID != "" {
			fav, err := e.Store.IsComicFavorite(source, mangaID)
			if err != nil {
				return nil, internalErr(err)
			}
			return map[string]bool{"favorite": fav}, nil
		}
		items, err := e.Store.ListComicFavorites()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/comic/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.ComicFavoriteEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.Source) == "" || strings.TrimSpace(entry.MangaID) == "" {
			return nil, invalidArg("source and mangaId are required")
		}
		fav, err := e.Store.ToggleComicFavorite(entry)
		if err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"favorite": fav}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/comic/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		mangaID := strings.TrimSpace(q.Get("mangaId"))
		if source == "" || mangaID == "" {
			return nil, invalidArg("source and mangaId are required")
		}
		fav, err := e.Store.IsComicFavorite(source, mangaID)
		if err != nil {
			return nil, internalErr(err)
		}
		if fav {
			if _, err := e.Store.ToggleComicFavorite(contract.ComicFavoriteEntry{
				Source:  source,
				MangaID: mangaID,
			}); err != nil {
				return nil, internalErr(err)
			}
		}
		return map[string]bool{"deleted": true}, nil
	})

	// Comic history
	e.Server.HandleAPI("GET /api/store/comic/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		mangaID := strings.TrimSpace(q.Get("mangaId"))
		if source != "" && mangaID != "" {
			entry, found, err := e.Store.GetComicHistory(source, mangaID)
			if err != nil {
				return nil, internalErr(err)
			}
			if !found {
				return nil, notFound("store", "comic history not found")
			}
			return entry, nil
		}
		items, err := e.Store.ListComicHistory()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/comic/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.ComicHistoryEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.Source) == "" || strings.TrimSpace(entry.MangaID) == "" {
			return nil, invalidArg("source and mangaId are required")
		}
		if err := e.Store.RecordComicHistory(entry); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	e.Server.HandleAPI("PUT /api/store/comic/history/position", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Source       string `json:"source"`
			MangaID      string `json:"mangaId"`
			ChapterID    string `json:"chapterId"`
			ChapterTitle string `json:"chapterTitle"`
			Page         int    `json:"page"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.Source) == "" || strings.TrimSpace(req.MangaID) == "" {
			return nil, invalidArg("source and mangaId are required")
		}
		if err := e.Store.UpdateComicPosition(req.Source, req.MangaID, req.ChapterID, req.ChapterTitle, req.Page); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"updated": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/comic/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := e.Store.ClearComicHistory(); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// Novel favorites
	e.Server.HandleAPI("GET /api/store/novel/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		novelID := strings.TrimSpace(q.Get("novelId"))
		if source != "" && novelID != "" {
			fav, err := e.Store.IsNovelFavorite(source, novelID)
			if err != nil {
				return nil, internalErr(err)
			}
			return map[string]bool{"favorite": fav}, nil
		}
		items, err := e.Store.ListNovelFavorites()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/novel/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.NovelFavoriteEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.Source) == "" || strings.TrimSpace(entry.NovelID) == "" {
			return nil, invalidArg("source and novelId are required")
		}
		fav, err := e.Store.ToggleNovelFavorite(entry)
		if err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"favorite": fav}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/novel/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		novelID := strings.TrimSpace(q.Get("novelId"))
		if source == "" || novelID == "" {
			return nil, invalidArg("source and novelId are required")
		}
		fav, err := e.Store.IsNovelFavorite(source, novelID)
		if err != nil {
			return nil, internalErr(err)
		}
		if fav {
			if _, err := e.Store.ToggleNovelFavorite(contract.NovelFavoriteEntry{
				Source:  source,
				NovelID: novelID,
			}); err != nil {
				return nil, internalErr(err)
			}
		}
		return map[string]bool{"deleted": true}, nil
	})

	// Novel history
	e.Server.HandleAPI("GET /api/store/novel/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		source := strings.TrimSpace(q.Get("source"))
		novelID := strings.TrimSpace(q.Get("novelId"))
		if source != "" && novelID != "" {
			entry, found, err := e.Store.GetNovelHistory(source, novelID)
			if err != nil {
				return nil, internalErr(err)
			}
			if !found {
				return nil, notFound("store", "novel history not found")
			}
			return entry, nil
		}
		items, err := e.Store.ListNovelHistory()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/novel/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.NovelHistoryEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.Source) == "" || strings.TrimSpace(entry.NovelID) == "" {
			return nil, invalidArg("source and novelId are required")
		}
		if err := e.Store.RecordNovelHistory(entry); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	e.Server.HandleAPI("PUT /api/store/novel/history/position", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Source       string `json:"source"`
			NovelID      string `json:"novelId"`
			ChapterID    string `json:"chapterId"`
			ChapterTitle string `json:"chapterTitle"`
			Paragraph    int    `json:"paragraph"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.Source) == "" || strings.TrimSpace(req.NovelID) == "" {
			return nil, invalidArg("source and novelId are required")
		}
		if err := e.Store.UpdateNovelPosition(req.Source, req.NovelID, req.ChapterID, req.ChapterTitle, req.Paragraph); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"updated": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/novel/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := e.Store.ClearNovelHistory(); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// Literature favorites & history
	e.Server.HandleAPI("GET /api/store/literature/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
			fav, err := e.Store.IsLiteratureFavorite(id)
			if err != nil {
				return nil, internalErr(err)
			}
			return map[string]bool{"favorite": fav}, nil
		}
		items, err := e.Store.ListLiteratureFavorites()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/literature/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			ID string `json:"id"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		req.ID = strings.TrimSpace(req.ID)
		if req.ID == "" {
			return nil, invalidArg("id is required")
		}
		fav, err := e.Store.ToggleLiteratureFavorite(req.ID)
		if err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"favorite": fav}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/literature/favorites", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			return nil, invalidArg("id is required")
		}
		fav, err := e.Store.IsLiteratureFavorite(id)
		if err != nil {
			return nil, internalErr(err)
		}
		if fav {
			if _, err := e.Store.ToggleLiteratureFavorite(id); err != nil {
				return nil, internalErr(err)
			}
		}
		return map[string]bool{"deleted": true}, nil
	})

	e.Server.HandleAPI("GET /api/store/literature/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		items, err := e.Store.ListLiteratureHistory()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/literature/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.LiteratureHistoryEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.ID) == "" {
			return nil, invalidArg("id is required")
		}
		if err := e.Store.RecordLiteratureHistory(entry); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/literature/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := e.Store.ClearLiteratureHistory(); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// List history
	e.Server.HandleAPI("GET /api/store/list-history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		items, err := e.Store.ListListHistory()
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/list-history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var entry contract.ListHistoryEntry
		if err := server.DecodeJSON(r, &entry); err != nil {
			return nil, err
		}
		if strings.TrimSpace(entry.Title) == "" || strings.TrimSpace(entry.Query.Path) == "" {
			return nil, invalidArg("title and query.path are required")
		}
		if err := e.Store.RecordListHistory(entry); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	toggleListPin := func(w http.ResponseWriter, r *http.Request) (any, error) {
		var query contract.VideoListQuery
		if err := server.DecodeJSON(r, &query); err != nil {
			return nil, err
		}
		if strings.TrimSpace(query.Path) == "" {
			return nil, invalidArg("path is required")
		}
		pinned, err := e.Store.ToggleListHistoryPin(query)
		if err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"pinned": pinned}, nil
	}
	e.Server.HandleAPI("PUT /api/store/list-history", toggleListPin)
	e.Server.HandleAPI("PUT /api/store/list-history/pin", toggleListPin)

	e.Server.HandleAPI("DELETE /api/store/list-history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := e.Store.ClearListHistory(); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// Search history
	e.Server.HandleAPI("GET /api/store/search-history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ns := strings.TrimSpace(r.URL.Query().Get("namespace"))
		items, err := e.Store.ListSearchHistory(ns)
		if err != nil {
			return nil, internalErr(err)
		}
		return items, nil
	})

	e.Server.HandleAPI("POST /api/store/search-history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Namespace string `json:"namespace"`
			Keyword   string `json:"keyword"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.Keyword) == "" {
			return nil, invalidArg("keyword is required")
		}
		if err := e.Store.RecordSearchHistory(req.Namespace, req.Keyword); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/search-history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ns := strings.TrimSpace(r.URL.Query().Get("namespace"))
		if err := e.Store.ClearSearchHistory(ns); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// Usage stats
	e.Server.HandleAPI("POST /api/store/usage/record", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Date       string                 `json:"date"`
			Category   contract.UsageCategory `json:"category"`
			DeltaMs    int64                  `json:"deltaMs"`
			DurationMs int64                  `json:"durationMs"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		date := strings.TrimSpace(req.Date)
		if date == "" {
			date = time.Now().Format(usageDateFormat)
		} else if _, err := time.Parse(usageDateFormat, date); err != nil {
			return nil, invalidArg("invalid date (want yyyy-MM-dd)")
		}
		delta := req.DeltaMs
		if delta == 0 {
			delta = req.DurationMs
		}
		if err := e.Store.RecordDuration(date, req.Category, delta); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"recorded": true}, nil
	})

	e.Server.HandleAPI("GET /api/store/usage/summary", func(w http.ResponseWriter, r *http.Request) (any, error) {
		today := strings.TrimSpace(r.URL.Query().Get("today"))
		if today == "" {
			today = time.Now().Format(usageDateFormat)
		} else if _, err := time.Parse(usageDateFormat, today); err != nil {
			return nil, invalidArg("invalid today date (want yyyy-MM-dd)")
		}
		summary, err := e.Store.GetSummary(today)
		if err != nil {
			return nil, internalErr(err)
		}
		return summary, nil
	})

	e.Server.HandleAPI("DELETE /api/store/usage", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := e.Store.ClearUsage(); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"cleared": true}, nil
	})

	// KV prefs & settings
	e.Server.HandleAPI("GET /api/store/kv/{ns}/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ns := strings.TrimSpace(r.PathValue("ns"))
		key := strings.TrimSpace(r.PathValue("key"))
		if ns == "" || key == "" {
			return nil, invalidArg("ns and key are required")
		}
		val, found, err := e.Store.GetKV(ns, key)
		if err != nil {
			return nil, internalErr(err)
		}
		return struct {
			Found bool   `json:"found"`
			Value string `json:"value"`
		}{
			Found: found,
			Value: val,
		}, nil
	})

	e.Server.HandleAPI("PUT /api/store/kv/{ns}/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ns := strings.TrimSpace(r.PathValue("ns"))
		key := strings.TrimSpace(r.PathValue("key"))
		if ns == "" || key == "" {
			return nil, invalidArg("ns and key are required")
		}
		var req struct {
			Value string `json:"value"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		if err := e.Store.SetKV(ns, key, req.Value); err != nil {
			return nil, internalErr(err)
		}
		return map[string]string{"value": req.Value}, nil
	})

	e.Server.HandleAPI("DELETE /api/store/kv/{ns}/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ns := strings.TrimSpace(r.PathValue("ns"))
		key := strings.TrimSpace(r.PathValue("key"))
		if ns == "" || key == "" {
			return nil, invalidArg("ns and key are required")
		}
		if err := e.Store.DeleteKV(ns, key); err != nil {
			return nil, internalErr(err)
		}
		return map[string]bool{"deleted": true}, nil
	})

	e.Server.HandleAPI("GET /api/store/settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		settings, err := e.Store.GetSettings()
		if err != nil {
			return nil, internalErr(err)
		}
		return settings, nil
	})

	e.Server.HandleAPI("PUT /api/store/settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var settings store.AppSettings
		if err := server.DecodeJSON(r, &settings); err != nil {
			return nil, err
		}
		if err := e.Store.SetSettings(settings); err != nil {
			return nil, internalErr(err)
		}
		normalized, err := e.Store.GetSettings()
		if err != nil {
			return nil, internalErr(err)
		}
		return normalized, nil
	})
}

// --- Sync & Google Drive (/api/sync/*) ---

func (e *Engine) registerSyncRoutes() {
	e.Server.HandleAPI("GET /api/sync/export", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		device := strings.TrimSpace(r.URL.Query().Get("device"))
		snap, err := e.Sync.Export(device)
		if err != nil {
			return nil, internalErr(err)
		}
		return snap, nil
	})

	e.Server.HandleAPI("POST /api/sync/import", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		raw, err := readSyncBody(r)
		if err != nil {
			return nil, err
		}
		res, err := e.Sync.ImportJSON(raw)
		if err != nil {
			return nil, internalErr(err)
		}
		return res, nil
	})

	e.Server.HandleAPI("POST /api/sync/merge", func(w http.ResponseWriter, r *http.Request) (any, error) {
		raw, err := readSyncBody(r)
		if err != nil {
			return nil, err
		}
		var req struct {
			Local  *syncdata.BackupSnapshot `json:"local"`
			Remote *syncdata.BackupSnapshot `json:"remote"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, invalidArg(fmt.Sprintf("invalid merge JSON: %v", err))
		}
		if req.Local != nil && req.Local.SchemaVersion != 0 &&
			(req.Local.SchemaVersion < 1 || req.Local.SchemaVersion > syncdata.CurrentSchemaVersion) {
			return nil, invalidArg(fmt.Sprintf("unsupported local schemaVersion: %d", req.Local.SchemaVersion))
		}
		if req.Remote != nil &&
			(req.Remote.SchemaVersion < 1 || req.Remote.SchemaVersion > syncdata.CurrentSchemaVersion) {
			return nil, invalidArg(fmt.Sprintf("unsupported remote schemaVersion: %d", req.Remote.SchemaVersion))
		}
		merged, changed := syncdata.MergeSnapshots(req.Local, req.Remote)
		return struct {
			Merged       *syncdata.BackupSnapshot `json:"merged"`
			ChangedCount int                      `json:"changedCount"`
		}{
			Merged:       merged,
			ChangedCount: changed,
		}, nil
	})

	e.Server.HandleAPI("GET /api/sync/lan/status", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		return e.Sync.LANStatus(), nil
	})

	e.Server.HandleAPI("POST /api/sync/lan/start", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		var req struct {
			Device        string `json:"device"`
			DeviceName    string `json:"deviceName"`
			ListenAddr    string `json:"listenAddr"`
			DiscoveryPort int    `json:"discoveryPort"`
		}
		if r.Body != nil {
			raw, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
			if len(bytes.TrimSpace(raw)) > 0 {
				if err := json.Unmarshal(raw, &req); err != nil {
					return nil, invalidArg(fmt.Sprintf("invalid lan start JSON: %v", err))
				}
			}
		}
		st, err := e.Sync.StartLANHost(syncdata.LANHostOptions{
			Device:        req.Device,
			DeviceName:    req.DeviceName,
			ListenAddr:    req.ListenAddr,
			DiscoveryPort: req.DiscoveryPort,
		})
		if err != nil {
			return nil, internalErr(err)
		}
		return st, nil
	})

	e.Server.HandleAPI("POST /api/sync/lan/stop", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		return e.Sync.StopLANHost(), nil
	})

	e.Server.HandleAPI("GET /api/sync/lan/discover", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		timeoutMs := 1500
		if raw := strings.TrimSpace(r.URL.Query().Get("timeoutMs")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n >= 200 && n <= 10000 {
				timeoutMs = n
			}
		}
		peers, err := e.Sync.DiscoverLANPeers(r.Context(), time.Duration(timeoutMs)*time.Millisecond)
		if err != nil {
			return nil, internalErr(err)
		}
		return peers, nil
	})

	e.Server.HandleAPI("GET /api/sync/lan/ping", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		addr := strings.TrimSpace(r.URL.Query().Get("address"))
		fp := strings.TrimSpace(r.URL.Query().Get("fingerprint"))
		res, err := e.Sync.PingLANPeer(r.Context(), addr, fp)
		if err != nil {
			return nil, internalErr(err)
		}
		return res, nil
	})

	e.Server.HandleAPI("POST /api/sync/lan/pair", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		var req struct {
			Address     string `json:"address"`
			PairCode    string `json:"pairCode"`
			Fingerprint string `json:"fingerprint"`
			DeviceID    string `json:"deviceId"`
			DeviceName  string `json:"deviceName"`
		}
		if err := server.DecodeJSON(r, &req); err != nil {
			return nil, err
		}
		res, err := e.Sync.PairWithLANPeer(r.Context(), req.Address, req.PairCode, req.Fingerprint, req.DeviceID, req.DeviceName)
		if err != nil {
			return nil, internalErr(err)
		}
		return res, nil
	})

	e.Server.HandleAPI("POST /api/sync/lan/sync-snapshot", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if e.Sync == nil {
			return nil, unsupported("sync manager not initialized")
		}
		raw, err := readSyncBody(r)
		if err != nil {
			return nil, err
		}
		var req struct {
			Address     string                   `json:"address"`
			PairCode    string                   `json:"pairCode"`
			TrustToken  string                   `json:"trustToken"`
			DeviceID    string                   `json:"deviceId"`
			ClientName  string                   `json:"clientName"`
			Fingerprint string                   `json:"fingerprint"`
			Scope       *syncdata.SyncScope      `json:"scope"`
			Snapshot    *syncdata.BackupSnapshot `json:"snapshot"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, invalidArg(fmt.Sprintf("invalid lan sync JSON: %v", err))
		}
		if req.Snapshot == nil {
			return nil, invalidArg("snapshot is required")
		}
		merged, res, err := e.Sync.SyncSnapshotWithLANPeer(r.Context(), syncdata.LANSyncClientRequest{
			Address:             req.Address,
			PairCode:            req.PairCode,
			TrustToken:          req.TrustToken,
			DeviceID:            req.DeviceID,
			ClientName:          req.ClientName,
			ExpectedFingerprint: req.Fingerprint,
			Scope:               req.Scope,
			Snapshot:            req.Snapshot,
		})
		if err != nil {
			return nil, internalErr(err)
		}
		return struct {
			Merged *syncdata.BackupSnapshot `json:"merged"`
			Result syncdata.LANSyncResult   `json:"result"`
		}{
			Merged: merged,
			Result: res,
		}, nil
	})
}

func readSyncBody(r *http.Request) ([]byte, error) {
	if r == nil || r.Body == nil {
		return nil, invalidArg("empty request body")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxSyncBodyBytes+1))
	if err != nil {
		return nil, invalidArg(fmt.Sprintf("read request body: %v", err))
	}
	if len(raw) > maxSyncBodyBytes {
		return nil, invalidArg("sync payload exceeds maximum allowed size")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, invalidArg("empty request body")
	}
	return raw, nil
}

// --- Helpers ---

func parsePageParam(raw string) int {
	p := parseIntParam(raw, 1)
	if p <= 0 {
		return 1
	}
	return p
}

func parseIntParam(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func parseBoolParam(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func parseCSVParams(values []string) []string {
	var out []string
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

func extractExtraFilters(q url.Values, excluded ...string) map[string]string {
	skip := make(map[string]struct{}, len(excluded))
	for _, k := range excluded {
		skip[k] = struct{}{}
	}
	filters := make(map[string]string)
	for k, vals := range q {
		if _, ignored := skip[k]; ignored {
			continue
		}
		if len(vals) == 0 {
			continue
		}
		if v := strings.TrimSpace(vals[0]); v != "" {
			filters[k] = v
		}
	}
	if len(filters) == 0 {
		return nil
	}
	return filters
}

func invalidArg(detail string) *contract.APIError {
	return &contract.APIError{
		Code:      contract.ErrInvalidArgument,
		Detail:    detail,
		Retryable: false,
	}
}

func notFound(source, detail string) *contract.APIError {
	return &contract.APIError{
		Code:      contract.ErrNotFound,
		Source:    source,
		Detail:    detail,
		Retryable: false,
	}
}

func unsupported(detail string) *contract.APIError {
	return &contract.APIError{
		Code:      contract.ErrUnsupported,
		Detail:    detail,
		Retryable: false,
	}
}

func internalErr(err error) *contract.APIError {
	var ae *contract.APIError
	if errors.As(err, &ae) {
		return ae
	}
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	return &contract.APIError{
		Code:      contract.ErrInternal,
		Detail:    detail,
		Retryable: false,
		Cause:     err,
	}
}
