package comic

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	comixPageSize           = 28
	comixChapterPageSize    = 30
	comixChapterConcurrency = 5
)

var (
	comixBrowseContentRatings = []string{"safe", "suggestive"}
	comixSearchContentRatings = []string{"safe", "suggestive", "erotica", "pornographic"}
)

// ComixAPI 实现 Comix 漫画源（预置双 SHA-256 签名、1024B XOR 解密、5 路分批并发章节分页与多汉化组去重）。
type ComixAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
	crypto *ComixCrypto
}

// NewComixAPI 创建 Comix 源实例（使用独立默认 ComixCrypto）。
func NewComixAPI(client *netx.SourceHTTPClient) *ComixAPI {
	return NewComixAPIWithCrypto(client, NewComixCrypto())
}

// NewComixAPIWithCrypto 使用指定 ComixCrypto 实例创建 Comix 源。
func NewComixAPIWithCrypto(client *netx.SourceHTTPClient, crypto *ComixCrypto) *ComixAPI {
	if crypto == nil {
		crypto = NewComixCrypto()
	}
	return &ComixAPI{
		meta:   mustMeta(contract.ComicSourceComix),
		client: client,
		crypto: crypto,
	}
}

func (a *ComixAPI) Meta() contract.ComicSourceMeta { return a.meta }

// Crypto 返回当前实例绑定的 ComixCrypto（便于测试与外部观察密钥状态）。
func (a *ComixAPI) Crypto() *ComixCrypto { return a.crypto }

func (a *ComixAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, _ map[string]string) (*contract.ComicListPage, error) {
	order := "chapter_updated_at"
	if feed == contract.ComicFeedPopular {
		order = "views_total"
	}
	result, err := a.request(ctx, "/manga", comixListParams(page, "", order, comixBrowseContentRatings))
	if err != nil {
		return nil, err
	}
	return a.parseList(result), nil
}

func (a *ComixAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	result, err := a.request(ctx, "/manga", comixListParams(page, query, "relevance", comixSearchContentRatings))
	if err != nil {
		return nil, err
	}
	return a.parseList(result), nil
}

func (a *ComixAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	var (
		detail    map[string]any
		firstPage map[string]any
		detailErr error
		firstErr  error
		wg        sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		detail, detailErr = a.request(ctx, "/manga/"+id, nil)
	}()
	go func() {
		defer wg.Done()
		firstPage, firstErr = a.requestChaptersPage(ctx, id, 1)
	}()
	wg.Wait()
	if detailErr != nil {
		return nil, detailErr
	}
	if firstErr != nil {
		return nil, firstErr
	}

	// NOTE: Comix 为多汉化组/多语言聚合源，同一章节号会返回多个不同 id 的版本。
	// 按归一化章节号去重并择优保留 1 条（英文/未标语言 > 官方版 > 非单行本 > 高票 > 带标题），避免同话重复出现。
	chaptersByKey := make(map[string]comixChapterCandidate)
	firstItems := parseComixChapters(firstPage)
	mergeComixChapterCandidates(chaptersByKey, firstItems)

	hasNext, _ := jsonBool(jsonAt(firstPage, "meta", "hasNext"))
	if hasNext && len(firstItems) > 0 {
		lastPage, hasLastPage := jsonInt(jsonAt(firstPage, "meta", "lastPage"))
		if hasLastPage && lastPage > 1 {
			for batchStart := 2; batchStart <= lastPage; batchStart += comixChapterConcurrency {
				batchEnd := batchStart + comixChapterConcurrency - 1
				if batchEnd > lastPage {
					batchEnd = lastPage
				}
				batchSize := batchEnd - batchStart + 1
				batchResults := make([][]comixChapterCandidate, batchSize)
				batchErrs := make([]error, batchSize)

				var bwg sync.WaitGroup
				bwg.Add(batchSize)
				for idx := 0; idx < batchSize; idx++ {
					pageNum := batchStart + idx
					slot := idx
					go func() {
						defer bwg.Done()
						res, err := a.requestChaptersPage(ctx, id, pageNum)
						if err != nil {
							batchErrs[slot] = err
							return
						}
						batchResults[slot] = parseComixChapters(res)
					}()
				}
				bwg.Wait()
				for _, bErr := range batchErrs {
					if bErr != nil {
						return nil, bErr
					}
				}
				for _, pageItems := range batchResults {
					mergeComixChapterCandidates(chaptersByKey, pageItems)
				}
			}
		} else {
			page := 2
			next := true
			for next {
				res, err := a.requestChaptersPage(ctx, id, page)
				if err != nil {
					return nil, err
				}
				items := parseComixChapters(res)
				mergeComixChapterCandidates(chaptersByKey, items)
				hn, _ := jsonBool(jsonAt(res, "meta", "hasNext"))
				next = hn && len(items) > 0
				page++
			}
		}
	}

	return a.buildDetail(id, detail, chaptersByKey), nil
}

func (a *ComixAPI) GetChapterPages(ctx context.Context, _ string, chapterID string) ([]contract.ComicImage, error) {
	result, err := a.request(ctx, "/chapters/"+chapterID, [][2]string{{"v", "0"}, {"w", "0"}})
	if err != nil {
		return nil, err
	}
	items := jsonArr(jsonAt(result, "pages", "items"))
	pages := make([]contract.ComicImage, 0, len(items))
	for _, raw := range items {
		obj := jsonObj(raw)
		if obj == nil {
			continue
		}
		if u, ok := jsonText(obj["url"]); ok && u != "" {
			// NOTE: Comix 图床（如 blogofanna.site）要求无 Referer（网页 img 带 referrerpolicy="no-referrer"），带 Referer 会返回 403。
			pages = append(pages, contract.ComicImage{URL: u, Referer: ""})
		}
	}
	return pages, nil
}

func (a *ComixAPI) requestChaptersPage(ctx context.Context, id string, page int) (map[string]any, error) {
	return a.request(ctx, "/manga/"+id+"/chapters", [][2]string{
		{"page", strconv.Itoa(page)},
		{"limit", strconv.Itoa(comixChapterPageSize)},
		{"order[number]", "asc"},
		{"v", "0"},
		{"w", "0"},
	})
}

type comixChapterCandidate struct {
	dedupeKey     string
	number        *big.Rat
	chapter       contract.ComicChapter
	englishOrUnset bool
	official      bool
	volumeRelease bool
	votes         int
	hasName       bool
	numericID     int64
}

func (c comixChapterCandidate) isBetterThan(other comixChapterCandidate) bool {
	if c.englishOrUnset != other.englishOrUnset {
		return c.englishOrUnset
	}
	if c.official != other.official {
		return c.official
	}
	if c.volumeRelease != other.volumeRelease {
		return !c.volumeRelease
	}
	if c.votes != other.votes {
		return c.votes > other.votes
	}
	if c.hasName != other.hasName {
		return c.hasName
	}
	return c.numericID > other.numericID
}

func parseComixChapters(result map[string]any) []comixChapterCandidate {
	items := jsonArr(result["items"])
	out := make([]comixChapterCandidate, 0, len(items))
	for _, raw := range items {
		ch := jsonObj(raw)
		if ch == nil {
			continue
		}
		chapterID, ok := jsonText(ch["id"])
		if !ok || chapterID == "" {
			continue
		}
		rawNumber := strings.TrimSpace(jsonTextOrEmpty(ch["number"]))
		displayNumber := rawNumber
		var numRat *big.Rat
		if plain, rat, valid := normalizeDecimal(rawNumber); valid {
			displayNumber = plain
			numRat = rat
		}
		name := strings.TrimSpace(jsonTextOrEmpty(ch["name"]))
		language := strings.TrimSpace(jsonTextOrEmpty(ch["language"]))
		dedupeKey := "id:" + chapterID
		if numRat != nil {
			dedupeKey = "num:" + displayNumber
		} else {
			numRat = new(big.Rat)
		}

		isOfficialBool, _ := jsonBool(ch["isOfficial"])
		isOfficialInt, _ := jsonInt(ch["isOfficial"])
		isVolBool, _ := jsonBool(ch["isVolumeRelease"])
		isVolInt, _ := jsonInt(ch["isVolumeRelease"])
		votes, _ := jsonInt(ch["votes"])
		numID, _ := strconv.ParseInt(chapterID, 10, 64)

		out = append(out, comixChapterCandidate{
			dedupeKey: dedupeKey,
			number:    numRat,
			chapter: contract.ComicChapter{
				ID:    chapterID,
				Title: joinNonEmpty(" · ", "Ch. "+displayNumber, name),
			},
			englishOrUnset: language == "" || strings.EqualFold(language, "en"),
			official:       isOfficialBool || isOfficialInt == 1,
			volumeRelease:  isVolBool || isVolInt == 1,
			votes:          votes,
			hasName:        name != "",
			numericID:      numID,
		})
	}
	return out
}

func mergeComixChapterCandidates(target map[string]comixChapterCandidate, incoming []comixChapterCandidate) bool {
	changed := false
	for _, cand := range incoming {
		existing, exists := target[cand.dedupeKey]
		if !exists || cand.isBetterThan(existing) {
			target[cand.dedupeKey] = cand
			changed = true
		}
	}
	return changed
}

func (a *ComixAPI) buildDetail(id string, detail map[string]any, chaptersByKey map[string]comixChapterCandidate) *contract.ComicDetail {
	cands := make([]comixChapterCandidate, 0, len(chaptersByKey))
	for _, c := range chaptersByKey {
		cands = append(cands, c)
	}
	sort.Slice(cands, func(i, j int) bool {
		if cmp := cands[i].number.Cmp(cands[j].number); cmp != 0 {
			return cmp < 0
		}
		return cands[i].numericID < cands[j].numericID
	})
	chapters := make([]contract.ComicChapter, 0, len(cands))
	for _, c := range cands {
		chapters = append(chapters, c.chapter)
	}

	var cover *contract.ComicImage
	if medium, ok := jsonText(jsonAt(detail, "poster", "medium")); ok && medium != "" {
		img := a.image(medium)
		cover = &img
	}
	authors := make([]string, 0)
	for _, raw := range jsonArr(detail["authors"]) {
		if t, ok := jsonText(jsonObj(raw)["title"]); ok && t != "" {
			authors = append(authors, t)
		}
	}
	tags := make([]string, 0)
	for _, raw := range jsonArr(detail["genres"]) {
		if t, ok := jsonText(jsonObj(raw)["title"]); ok && t != "" {
			tags = append(tags, t)
		}
	}

	return &contract.ComicDetail{
		ID:          id,
		Title:       jsonTextOrEmpty(detail["title"]),
		Cover:       cover,
		Authors:     authors,
		Description: jsonTextOrEmpty(detail["synopsis"]),
		Status:      jsonTextOrEmpty(detail["status"]),
		Tags:        tags,
		Chapters:    chapters,
	}
}

func (a *ComixAPI) parseList(result map[string]any) *contract.ComicListPage {
	rawItems := jsonArr(result["items"])
	items := make([]contract.ComicSummary, 0, len(rawItems))
	for _, raw := range rawItems {
		comic := jsonObj(raw)
		if comic == nil {
			continue
		}
		id, ok := jsonText(comic["hid"])
		if !ok || id == "" {
			continue
		}
		var cover *contract.ComicImage
		if medium, ok := jsonText(jsonAt(comic, "poster", "medium")); ok && medium != "" {
			img := a.image(medium)
			cover = &img
		}
		subtitle := ""
		if latest, ok := jsonText(comic["latestChapter"]); ok && latest != "" {
			subtitle = "Ch. " + latest
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    jsonTextOrEmpty(comic["title"]),
			Cover:    cover,
			Subtitle: subtitle,
			Badge:    strings.TrimSpace(jsonTextOrEmpty(comic["status"])),
		})
	}
	hasNext, _ := jsonBool(jsonAt(result, "meta", "hasNext"))
	page, ok := jsonInt(jsonAt(result, "meta", "page"))
	if !ok {
		page = 1
	}
	var nextPage *int
	if hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{
		Items:    items,
		NextPage: nextPage,
	}
}

func comixListParams(page int, keyword, order string, contentRatings []string) [][2]string {
	params := make([][2]string, 0, 4+len(contentRatings))
	params = append(params, [2]string{"page", strconv.Itoa(page)})
	params = append(params, [2]string{"limit", strconv.Itoa(comixPageSize)})
	if keyword != "" {
		params = append(params, [2]string{"keyword", keyword})
	}
	params = append(params, [2]string{"order[" + order + "]", "desc"})
	for idx, rating := range contentRatings {
		params = append(params, [2]string{fmt.Sprintf("content_rating[%d]", idx), rating})
	}
	return params
}

func (a *ComixAPI) request(ctx context.Context, path string, params [][2]string) (map[string]any, error) {
	refreshed := false
	for {
		mat := a.crypto.CurrentMaterial()
		base := a.crypto.ActiveBaseURL()
		token := SignComix(path, params, mat)
		queryParams := make([][2]string, 0, len(params)+1)
		queryParams = append(queryParams, params...)
		queryParams = append(queryParams, [2]string{"_", token})
		reqURL := base + "/api/v1" + path + "?" + buildOrderedQuery(queryParams)

		body, err := a.client.Get(
			ctx,
			reqURL,
			netx.WithReferer(base+"/"),
			netx.WithAccept("application/json"),
			netx.WithHeader("X-Requested-With", "XMLHttpRequest"),
		)
		if err != nil {
			if refreshed || !shouldRefreshComixKey(err) {
				return nil, err
			}
			if !a.crypto.TryRefresh(ctx, a.client, mat.KeyID) {
				return nil, err
			}
			refreshed = true
			continue
		}

		root := parseJSONObj(body)
		if root == nil {
			root = map[string]any{}
		}
		decoded := root
		if enc, ok := jsonText(root["e"]); ok && enc != "" {
			plain, decErr := DecryptComix(enc, mat)
			if decErr != nil {
				return nil, decErr
			}
			if obj := parseJSONObj(plain); obj != nil {
				decoded = obj
			}
		}
		if res := jsonObj(decoded["result"]); res != nil {
			return res, nil
		}
		return decoded, nil
	}
}

func shouldRefreshComixKey(err error) bool {
	var ae *contract.APIError
	if !errors.As(err, &ae) {
		return false
	}
	if ae.Code != contract.ErrHTTPStatus || ae.HTTPStatus != 403 {
		return false
	}
	if strings.Contains(ae.Detail, `"captcha_required"`) {
		return false
	}
	return strings.Contains(ae.Detail, "key_retired") || strings.Contains(ae.Detail, "Invalid token")
}

func (a *ComixAPI) image(path string) contract.ComicImage {
	u := path
	if !strings.HasPrefix(path, "https://") {
		u = a.crypto.ActiveBaseURL() + path
	}
	return contract.ComicImage{URL: u, Referer: ""}
}
