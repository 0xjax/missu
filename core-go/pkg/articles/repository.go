package articles

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"

	"app.missu/core/pkg/contract"
)

type articleEnvelope struct {
	Articles []contract.Article `json:"articles"`
}

// Repository 管理离线首页科普文章列表（与 Android ArticleRepository.kt 同构）。
type Repository struct {
	articles []contract.Article
	byID     map[string]int
}

// LoadFile 从磁盘加载 articles.json。
func LoadFile(path string) (*Repository, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read articles json %s: %w", path, err)
	}
	return LoadBytes(data)
}

// LoadBytes 从内存 JSON 字节加载文章列表。
func LoadBytes(data []byte) (*Repository, error) {
	var env articleEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("parse articles json: %w", err)
	}
	byID := make(map[string]int, len(env.Articles))
	for i, a := range env.Articles {
		byID[a.ID] = i
	}
	return &Repository{
		articles: env.Articles,
		byID:     byID,
	}, nil
}

// List 返回全部文章的深拷贝切片。
func (r *Repository) List() []contract.Article {
	out := make([]contract.Article, len(r.articles))
	for i, a := range r.articles {
		out[i] = cloneArticle(a)
	}
	return out
}

// GetByID 按文章 ID 查找文章。
func (r *Repository) GetByID(id string) (*contract.Article, bool) {
	idx, ok := r.byID[id]
	if !ok {
		return nil, false
	}
	cp := cloneArticle(r.articles[idx])
	return &cp, true
}

// SelectNext 按 Android selectNextArticle 规则挑选下一篇推荐文章：
// 1. 优先排除 currentID 与 recentIDs；
// 2. 若全部已读则仅排除 currentID；
// 3. 若仅剩一篇则从全集抽取。
func (r *Repository) SelectNext(currentID string, recentIDs []string, rng *rand.Rand) *contract.Article {
	if len(r.articles) == 0 {
		return nil
	}
	recentSet := make(map[string]struct{}, len(recentIDs))
	for _, id := range recentIDs {
		recentSet[id] = struct{}{}
	}

	candidates := make([]contract.Article, 0, len(r.articles))
	for _, a := range r.articles {
		if a.ID == currentID {
			continue
		}
		if _, seen := recentSet[a.ID]; seen {
			continue
		}
		candidates = append(candidates, a)
	}
	if len(candidates) == 0 {
		for _, a := range r.articles {
			if a.ID != currentID {
				candidates = append(candidates, a)
			}
		}
	}
	if len(candidates) == 0 {
		candidates = r.articles
	}

	var idx int
	if rng != nil {
		idx = rng.Intn(len(candidates))
	} else {
		idx = rand.Intn(len(candidates))
	}
	cp := cloneArticle(candidates[idx])
	return &cp
}

func cloneArticle(a contract.Article) contract.Article {
	cp := a
	if len(a.Paragraphs) > 0 {
		cp.Paragraphs = make([]string, len(a.Paragraphs))
		copy(cp.Paragraphs, a.Paragraphs)
	}
	return cp
}
