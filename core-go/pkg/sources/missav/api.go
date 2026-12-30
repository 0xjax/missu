package missav

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	createPlaylistPath = "/playlists/create"
	challengeRounds    = 1
)

// APIOptions 配置 MissAV 站点 API 客户端。
type APIOptions struct {
	Client      *netx.MissavHTTPClient
	Challenge   contract.ChallengeHandler
	Credentials contract.CredentialsProvider
}

// API 实现与 Android `:core` `MissavApi.kt` 1:1 同构的 25 个站点接口。
type API struct {
	client      *netx.MissavHTTPClient
	challenge   contract.ChallengeHandler
	credentials contract.CredentialsProvider
}

// NewAPI 创建 MissAV 站点接口实例。
func NewAPI(opts APIOptions) *API {
	client := opts.Client
	if client == nil {
		client = netx.NewMissavHTTPClient(netx.MissavClientOptions{})
	}
	return &API{
		client:      client,
		challenge:   opts.Challenge,
		credentials: opts.Credentials,
	}
}

// GetHome 获取首页板块与视频卡片。
func (a *API) GetHome(ctx context.Context) ([]contract.HomeSection, error) {
	return parsePage(ctx, a, "/", ParseHome)
}

// GetNavGroups 获取首页导航分组（「频道」数据源）。
func (a *API) GetNavGroups(ctx context.Context) ([]contract.NavGroup, error) {
	return parsePage(ctx, a, "/", ParseNav)
}

// GetVideoDetail 获取详情页并顺带查询收藏状态（收藏接口抖动不阻断详情页返回）。
func (a *API) GetVideoDetail(ctx context.Context, id string) (*contract.VideoDetail, error) {
	detail, err := parsePage(ctx, a, "/"+id, func(rawHTML string) contract.VideoDetail {
		return ParseDetail(rawHTML, id)
	})
	if err != nil {
		return nil, err
	}
	if detail.InternalID == "" {
		return &detail, nil
	}
	saved, saveErr := a.IsSaved(ctx, detail.InternalID)
	if saveErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		saved = false
	}
	detail.Saved = saved
	return &detail, nil
}

// IsSaved 查询影片是否已收藏（根路径 `/api/items/{id}/view`）。
func (a *API) IsSaved(ctx context.Context, internalID string) (bool, error) {
	return withAuthRetry(ctx, a, func() (bool, error) {
		return withChallengeRetry(ctx, a, func() (bool, error) {
			rawJSON, err := a.client.RequestJSON(ctx, http.MethodGet, "/api/items/"+internalID+"/view", "", true)
			if err != nil {
				return false, err
			}
			return ParseSavedState(rawJSON), nil
		})
	})
}

// SetSaved 收藏或取消收藏影片（根路径 POST/DELETE `/api/items/{id}/save`）。
func (a *API) SetSaved(ctx context.Context, internalID string, saved bool) error {
	method := http.MethodDelete
	if saved {
		method = http.MethodPost
	}
	_, err := withAuthRetry(ctx, a, func() (struct{}, error) {
		return withChallengeRetry(ctx, a, func() (struct{}, error) {
			_, reqErr := a.client.RequestJSON(ctx, method, "/api/items/"+internalID+"/save", "", true)
			return struct{}{}, reqErr
		})
	})
	return err
}

// HTML 拉取指定站点路径的原始 HTML（带人机验证重试）。
func (a *API) HTML(ctx context.Context, path string) (string, error) {
	return a.fetchPage(ctx, path)
}

// Login 使用邮箱与密码登录：先清空 Cookie 罐，再 POST `/{lang}/api/login`；
// 401 映射为 contract.ErrInvalidCredentials，不与会话失效混用。
func (a *API) Login(ctx context.Context, email, password string) (*contract.AccountUser, error) {
	payloadBytes, err := json.Marshal(struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}{
		Email:    email,
		Password: password,
		Remember: true,
	})
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)

	// NOTE: 仅在登录前清一次本域会话 Cookie（置于 withChallengeRetry 之外），
	// 既清除失效的旧会话，又避免 Cloudflare 挑战通过重试时误删刚拿到的 cf_clearance 及其他 28 源 Cookie。
	a.client.ClearSessionCookies()

	body, err := withChallengeRetry(ctx, a, func() (string, error) {
		resp, postErr := a.client.PostJSON(ctx, "/api/login", payload)
		if postErr != nil {
			if contract.HasCode(postErr, contract.ErrSessionExpired) {
				return "", contract.NewInvalidCredentialsError("missav")
			}
			return "", postErr
		}
		return resp, nil
	})
	if err != nil {
		return nil, err
	}

	var parsed struct {
		User *struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	username := ""
	if json.Unmarshal([]byte(body), &parsed) == nil && parsed.User != nil {
		username = parsed.User.Name
	}
	return &contract.AccountUser{
		Email:    email,
		Username: username,
	}, nil
}

// CheckSession 校验会话：仅当受保护页面被 302 回首页 `/` 时返回 false。
func (a *API) CheckSession(ctx context.Context) bool {
	_, err := a.client.FetchHTML(ctx, "/playlists")
	if err != nil && contract.HasCode(err, contract.ErrSessionExpired) {
		return false
	}
	return true
}

// Logout 执行 GET `/logout` 并清空 MissAV 本域会话 Cookie（保留其他源站与 CF 通行证）。
func (a *API) Logout(ctx context.Context) {
	_, _ = a.client.FetchHTML(ctx, "/logout")
	a.client.ClearSessionCookies()
}

// GetVideoPlaylists 查询影片可加入的片单及当前加入状态（根路径 `/api/playlists/{dvdId}`）。
func (a *API) GetVideoPlaylists(ctx context.Context, dvdID string) ([]contract.VideoPlaylist, error) {
	return withAuthRetry(ctx, a, func() ([]contract.VideoPlaylist, error) {
		return withChallengeRetry(ctx, a, func() ([]contract.VideoPlaylist, error) {
			rawJSON, err := a.client.RequestJSON(ctx, http.MethodGet, "/api/playlists/"+dvdID, "", true)
			if err != nil {
				return nil, err
			}
			return ParseVideoPlaylists(rawJSON), nil
		})
	})
}

// SetPlaylistMembership 将影片加入或移出片单（POST `/api/playlists/add|remove`）。
func (a *API) SetPlaylistMembership(ctx context.Context, dvdID, key string, added bool) error {
	payloadBytes, err := json.Marshal(struct {
		DVDID string `json:"dvdId"`
		Key   string `json:"key"`
	}{
		DVDID: dvdID,
		Key:   key,
	})
	if err != nil {
		return err
	}
	path := "/api/playlists/remove"
	if added {
		path = "/api/playlists/add"
	}
	_, err = withAuthRetry(ctx, a, func() (struct{}, error) {
		return withChallengeRetry(ctx, a, func() (struct{}, error) {
			_, reqErr := a.client.RequestJSON(ctx, http.MethodPost, path, string(payloadBytes), true)
			return struct{}{}, reqErr
		})
	})
	return err
}

// RemovePlaylistItem 在片单详情页中移除指定影片（DELETE `/api/playlists/{playlistId}/{dvdId}`）。
func (a *API) RemovePlaylistItem(ctx context.Context, playlistID, dvdID string) error {
	_, err := withAuthRetry(ctx, a, func() (struct{}, error) {
		return withChallengeRetry(ctx, a, func() (struct{}, error) {
			_, reqErr := a.client.RequestJSON(ctx, http.MethodDelete, "/api/playlists/"+playlistID+"/"+dvdID, "", true)
			return struct{}{}, reqErr
		})
	})
	return err
}

// ReloginWithRemembered 使用记住的凭据主动重登；若凭据失效则清理本地存储。
func (a *API) ReloginWithRemembered(ctx context.Context) bool {
	if a.credentials == nil {
		return false
	}
	creds, err := a.credentials.Load()
	if err != nil || creds == nil {
		return false
	}
	if _, loginErr := a.Login(ctx, creds.Email, creds.Password); loginErr != nil {
		if contract.HasCode(loginErr, contract.ErrInvalidCredentials) {
			_ = a.credentials.Clear()
		}
		return false
	}
	return true
}

// CreatePlaylist 通过 Blade 表单新建片单（GET `/playlists/create` → POST 表单）。
func (a *API) CreatePlaylist(ctx context.Context, name string, isPublic bool, description *string) error {
	form, err := withAuthRetry(ctx, a, func() (*PlaylistForm, error) {
		parsed, fetchErr := parsePage(ctx, a, createPlaylistPath, ParseCreateForm)
		if fetchErr != nil {
			return nil, fetchErr
		}
		if parsed == nil {
			return nil, contract.NewParseEmptyError("missav", "playlist create form not found")
		}
		return parsed, nil
	})
	if err != nil {
		return err
	}

	fields := make(map[string]string, len(form.Fields)+3)
	maps.Copy(fields, form.Fields)
	fields[form.NameField] = name
	if isPublic {
		fields["is_public"] = "1"
	} else {
		fields["is_public"] = "0"
	}
	if description != nil {
		fields["description"] = *description
	}

	target := strings.TrimSpace(form.Action)
	if target == "" {
		target = createPlaylistPath
	}
	_, err = withAuthRetry(ctx, a, func() (struct{}, error) {
		return withChallengeRetry(ctx, a, func() (struct{}, error) {
			_, postErr := a.client.PostForm(ctx, target, fields)
			return struct{}{}, postErr
		})
	})
	return err
}

// GetPlaylistEdit 读取「修改片单」页（当前值 + 更新表单 + 删除表单）。
func (a *API) GetPlaylistEdit(ctx context.Context, id string) (*PlaylistEditPage, error) {
	return withAuthRetry(ctx, a, func() (*PlaylistEditPage, error) {
		parsed, err := parsePage(ctx, a, "/playlists/"+id+"/edit", ParseEditForm)
		if err != nil {
			return nil, err
		}
		if parsed == nil {
			return nil, contract.NewParseEmptyError("missav", "playlist edit form not found")
		}
		return parsed, nil
	})
}

// UpdatePlaylist 更新片单名称、描述与公开状态。
func (a *API) UpdatePlaylist(ctx context.Context, id, name, description string, isPublic bool) error {
	page, err := a.GetPlaylistEdit(ctx, id)
	if err != nil {
		return err
	}
	fields := make(map[string]string, len(page.Update.Fields)+3)
	maps.Copy(fields, page.Update.Fields)
	fields[page.Update.NameField] = name
	fields["description"] = description
	if isPublic {
		fields["is_public"] = "1"
	} else {
		fields["is_public"] = "0"
	}

	target := strings.TrimSpace(page.Update.Action)
	if target == "" {
		target = "/playlists/" + id + "/edit"
	}
	_, err = withAuthRetry(ctx, a, func() (struct{}, error) {
		return withChallengeRetry(ctx, a, func() (struct{}, error) {
			_, postErr := a.client.PostForm(ctx, target, fields)
			return struct{}{}, postErr
		})
	})
	return err
}

// DeletePlaylist 提交修改页中的删除表单（`_method=delete` + `_token`）。
func (a *API) DeletePlaylist(ctx context.Context, id string) error {
	page, err := a.GetPlaylistEdit(ctx, id)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(page.DeleteAction)
	if target == "" {
		target = "/playlists/" + id
	}
	_, err = withAuthRetry(ctx, a, func() (struct{}, error) {
		return withChallengeRetry(ctx, a, func() (struct{}, error) {
			_, postErr := a.client.PostForm(ctx, target, page.DeleteFields)
			return struct{}{}, postErr
		})
	})
	return err
}

// GetPlaylists 获取我的片单列表（`/playlists` HTML）。
func (a *API) GetPlaylists(ctx context.Context) ([]contract.PlaylistSummary, error) {
	return withAuthRetry(ctx, a, func() ([]contract.PlaylistSummary, error) {
		return parsePage(ctx, a, "/playlists", ParsePlaylists)
	})
}

// GetPlaylistDetail 获取片单详情（`/playlists/{id}` HTML）。
func (a *API) GetPlaylistDetail(ctx context.Context, id string) (*contract.PlaylistDetail, error) {
	return withAuthRetry(ctx, a, func() (*contract.PlaylistDetail, error) {
		detail, err := parsePage(ctx, a, "/playlists/"+id, ParsePlaylistDetail)
		if err != nil {
			return nil, err
		}
		return &detail, nil
	})
}

// GetDirectory 获取目录页（`/actresses` / `/genres` / `/makers`）。
func (a *API) GetDirectory(ctx context.Context, kind string, page int, sortParam string) (*contract.DirectoryList, error) {
	if page <= 0 {
		page = 1
	}
	params := make([]string, 0, 2)
	if sortParam != "" {
		params = append(params, "sort="+sortParam)
	}
	if page > 1 {
		params = append(params, "page="+strconv.Itoa(page))
	}
	path := "/" + kind
	if len(params) > 0 {
		path += "?" + strings.Join(params, "&")
	}
	res, err := parsePage(ctx, a, path, func(rawHTML string) contract.DirectoryList {
		return ParseDirectory(rawHTML, kind, page)
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GetActressRanking 获取女优月榜（独立路径 `/actresses/ranking`）。
func (a *API) GetActressRanking(ctx context.Context, page int) (*contract.DirectoryList, error) {
	if page <= 0 {
		page = 1
	}
	path := "/actresses/ranking"
	if page > 1 {
		path = fmt.Sprintf("/actresses/ranking?page=%d", page)
	}
	res, err := parsePage(ctx, a, path, func(rawHTML string) contract.DirectoryList {
		return ParseDirectory(rawHTML, "actresses", page)
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GetActresses 获取带筛选与排序的女优目录。
func (a *API) GetActresses(ctx context.Context, page int, sortParam string, filters map[string]string) (*contract.DirectoryList, error) {
	if page <= 0 {
		page = 1
	}
	params := make([]string, 0, len(filters)+2)
	if sortParam != "" {
		params = append(params, "sort="+sortParam)
	}
	if len(filters) > 0 {
		keys := make([]string, 0, len(filters))
		for k := range filters {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if v := filters[k]; v != "" {
				params = append(params, k+"="+v)
			}
		}
	}
	if page > 1 {
		params = append(params, "page="+strconv.Itoa(page))
	}
	path := "/actresses"
	if len(params) > 0 {
		path += "?" + strings.Join(params, "&")
	}
	res, err := parsePage(ctx, a, path, func(rawHTML string) contract.DirectoryList {
		return ParseDirectory(rawHTML, "actresses", page)
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GetVideos 获取通用视频列表页（支持 sort / filter / page）。
func (a *API) GetVideos(
	ctx context.Context,
	path string,
	page int,
	sortParam contract.VideoListSort,
	filter contract.VideoListFilter,
) (*contract.VideoList, error) {
	if page <= 0 {
		page = 1
	}
	target := contract.VideoListPath(path, page, sortParam, filter)
	res, err := parsePage(ctx, a, target, func(rawHTML string) contract.VideoList {
		return ParseVideoList(rawHTML, page)
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GetSaved 获取收藏列表（`/saved`），未登录被 302 回首页时自动重登并重试。
func (a *API) GetSaved(ctx context.Context, page int) (*contract.VideoList, error) {
	if page <= 0 {
		page = 1
	}
	path := "/saved"
	if page > 1 {
		path = fmt.Sprintf("/saved?page=%d", page)
	}
	return withAuthRetry(ctx, a, func() (*contract.VideoList, error) {
		res, err := parsePage(ctx, a, path, func(rawHTML string) contract.VideoList {
			return ParseVideoList(rawHTML, page)
		})
		if err != nil {
			return nil, err
		}
		return &res, nil
	})
}

// SearchVideos 搜索影片（`/search/{keyword}`），关键词按 encodeURIComponent 编码空格为 `%20`。
func (a *API) SearchVideos(
	ctx context.Context,
	keyword string,
	page int,
	sortParam contract.VideoListSort,
	filter contract.VideoListFilter,
) (*contract.VideoList, error) {
	if page <= 0 {
		page = 1
	}
	encoded := encodePathSegment(keyword)
	target := contract.VideoListPath("/search/"+encoded, page, sortParam, filter)
	res, err := parsePage(ctx, a, target, func(rawHTML string) contract.VideoList {
		return ParseVideoList(rawHTML, page)
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// WithAuthRetry 对外暴露的受保护请求包装器：会话失效时用记住的凭据自动重登一次再重试。
func (a *API) WithAuthRetry(ctx context.Context, fn func() error) error {
	_, err := withAuthRetry(ctx, a, func() (struct{}, error) {
		return struct{}{}, fn()
	})
	return err
}

func withAuthRetry[T any](ctx context.Context, a *API, fn func() (T, error)) (T, error) {
	res, err := fn()
	if err == nil || !contract.HasCode(err, contract.ErrSessionExpired) {
		return res, err
	}
	var zero T
	if a.credentials == nil {
		return zero, err
	}
	creds, loadErr := a.credentials.Load()
	if loadErr != nil || creds == nil {
		return zero, err
	}
	if _, reloginErr := a.Login(ctx, creds.Email, creds.Password); reloginErr != nil {
		if contract.HasCode(reloginErr, contract.ErrInvalidCredentials) {
			_ = a.credentials.Clear()
		}
		return zero, err
	}
	return fn()
}

func parsePage[T any](ctx context.Context, a *API, path string, parser func(string) T) (T, error) {
	rawHTML, err := a.fetchPage(ctx, path)
	if err != nil {
		var zero T
		return zero, err
	}
	return parser(rawHTML), nil
}

func (a *API) fetchPage(ctx context.Context, path string) (string, error) {
	return a.fetchPageRounds(ctx, path, challengeRounds)
}

func (a *API) fetchPageRounds(ctx context.Context, path string, rounds int) (string, error) {
	rawHTML, err := a.client.FetchHTML(ctx, path)
	if err == nil || !contract.HasCode(err, contract.ErrChallengeRequired) {
		return rawHTML, err
	}
	if a.challenge == nil {
		return "", err
	}
	res, verifyErr := a.challenge.Verify(ctx, contract.ChallengeRequest{
		URL:            a.localizedURL(path),
		Kind:           contract.ChallengeCloudflare,
		UserAgent:      a.client.Config().UserAgent(),
		AcceptLanguage: a.client.Config().AcceptLanguage(),
	})
	if verifyErr != nil || !res.Passed {
		return "", err
	}
	if res.HTML != "" {
		return res.HTML, nil
	}
	rawHTML2, err2 := a.client.FetchHTML(ctx, path)
	if err2 != nil && contract.HasCode(err2, contract.ErrChallengeRequired) && rounds > 1 {
		return a.fetchPageRounds(ctx, path, rounds-1)
	}
	return rawHTML2, err2
}

func withChallengeRetry[T any](ctx context.Context, a *API, fn func() (T, error)) (T, error) {
	return withChallengeRetryRounds(ctx, a, fn, challengeRounds)
}

func withChallengeRetryRounds[T any](ctx context.Context, a *API, fn func() (T, error), rounds int) (T, error) {
	res, err := fn()
	if err == nil || !contract.HasCode(err, contract.ErrChallengeRequired) {
		return res, err
	}
	var zero T
	if a.challenge == nil {
		return zero, err
	}
	verifyRes, verifyErr := a.challenge.Verify(ctx, contract.ChallengeRequest{
		URL:            a.localizedURL("/"),
		Kind:           contract.ChallengeCloudflare,
		UserAgent:      a.client.Config().UserAgent(),
		AcceptLanguage: a.client.Config().AcceptLanguage(),
	})
	if verifyErr != nil || !verifyRes.Passed {
		return zero, err
	}
	res2, err2 := fn()
	if err2 != nil && contract.HasCode(err2, contract.ErrChallengeRequired) && rounds > 1 {
		return withChallengeRetryRounds(ctx, a, fn, rounds-1)
	}
	return res2, err2
}

func (a *API) localizedURL(path string) string {
	return a.client.BaseURL() + a.client.Config().LocalizedPath(path)
}
