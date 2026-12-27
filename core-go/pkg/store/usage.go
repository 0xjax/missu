package store

import (
	"fmt"
	"time"

	"app.missu/core/pkg/contract"
)

const (
	usageDateLayout        = "2006-01-02"
	dominantMinActiveDays  = 3
	dominantMinContentMs   = int64(30 * 60 * 1000) // 30 分钟
	dominantShareThreshold = int64(60)             // 60%
)

var allUsageCategories = []contract.UsageCategory{
	contract.UsageLiterature,
	contract.UsageNovels,
	contract.UsageVideos,
	contract.UsageComics,
	contract.UsageOther,
}

var contentUsageCategories = []contract.UsageCategory{
	contract.UsageLiterature,
	contract.UsageNovels,
	contract.UsageVideos,
	contract.UsageComics,
}

// RecordDuration 累加指定日期与分类的前台使用时长，并自动清理超过 90 天窗口的历史记录。
func (s *Store) RecordDuration(date string, category contract.UsageCategory, deltaMs int64) error {
	if deltaMs <= 0 {
		return nil
	}
	parsedDate, err := time.Parse(usageDateLayout, date)
	if err != nil {
		return fmt.Errorf("invalid usage date %q (want yyyy-MM-dd): %w", date, err)
	}
	if !isValidUsageCategory(category) {
		category = contract.UsageOther
	}
	cutoff := parsedDate.AddDate(0, 0, -(UsageRetainedDays - 1)).Format(usageDateLayout)

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO usage_stats(date, category, duration_ms)
		VALUES (?, ?, ?)
		ON CONFLICT(date, category) DO UPDATE SET
			duration_ms = usage_stats.duration_ms + excluded.duration_ms`,
		date, string(category), deltaMs,
	)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM usage_stats WHERE date < ?`, cutoff); err != nil {
		return err
	}
	return tx.Commit()
}

// ClearUsage 清空全部本地使用统计及跨端分设备使用记录。
func (s *Store) ClearUsage() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM usage_stats`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM kv_prefs WHERE namespace = ? AND key = ?`, NamespaceSync, "usage_by_device"); err != nil {
		return err
	}
	return tx.Commit()
}

// GetSummary 以 today（yyyy-MM-dd）为锚点计算当日、近 7 日、近 30 日统计与主导内容分类。
func (s *Store) GetSummary(today string) (*contract.UsageSummary, error) {
	endDate, err := time.Parse(usageDateLayout, today)
	if err != nil {
		return nil, fmt.Errorf("invalid today date %q (want yyyy-MM-dd): %w", today, err)
	}
	start30 := endDate.AddDate(0, 0, -29)
	start30Str := start30.Format(usageDateLayout)

	s.mu.Lock()
	rows, err := s.db.Query(`
		SELECT date, category, duration_ms
		FROM usage_stats
		WHERE date >= ? AND date <= ?`, start30Str, today)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}

	byDate := make(map[string]map[contract.UsageCategory]int64, 30)
	for rows.Next() {
		var (
			d   string
			cat string
			ms  int64
		)
		if err := rows.Scan(&d, &cat, &ms); err != nil {
			rows.Close()
			s.mu.Unlock()
			return nil, err
		}
		if ms <= 0 {
			continue
		}
		m, ok := byDate[d]
		if !ok {
			m = make(map[contract.UsageCategory]int64)
			byDate[d] = m
		}
		m[contract.UsageCategory(cat)] += ms
	}
	scanErr := rows.Err()
	rows.Close()
	s.mu.Unlock()
	if scanErr != nil {
		return nil, scanErr
	}

	// 构建连续 30 天与近 7 天按日期升序排列的每日记录
	last30 := make([]contract.UsageDayRecord, 30)
	for i := 0; i < 30; i++ {
		dStr := endDate.AddDate(0, 0, i-29).Format(usageDateLayout)
		rec := contract.UsageDayRecord{
			Date:       dStr,
			ByCategory: make(map[contract.UsageCategory]int64),
		}
		if dayMap, ok := byDate[dStr]; ok {
			for cat, ms := range dayMap {
				rec.ByCategory[cat] = ms
				rec.TotalMs += ms
			}
		}
		last30[i] = rec
	}

	last7 := make([]contract.UsageDayRecord, 7)
	copy(last7, last30[23:])

	// 今日汇总
	todayByCat := make(map[contract.UsageCategory]int64, len(allUsageCategories))
	for _, cat := range allUsageCategories {
		todayByCat[cat] = 0
	}
	var todayTotal int64
	if dayMap, ok := byDate[today]; ok {
		for cat, ms := range dayMap {
			todayByCat[cat] = ms
			todayTotal += ms
		}
	}

	// 近 7 日总量、日均与内容主导分类判定（与 HomeIntroContent.kt 100% 同构）
	var (
		total7             int64
		contentActiveDays7 int
		contentTotalMs7    int64
		contentTotals      = make(map[contract.UsageCategory]int64, len(contentUsageCategories))
	)
	for _, day := range last7 {
		total7 += day.TotalMs
		dayHasContent := false
		for _, cat := range contentUsageCategories {
			if ms := day.ByCategory[cat]; ms > 0 {
				dayHasContent = true
				contentTotalMs7 += ms
				contentTotals[cat] += ms
			}
		}
		if dayHasContent {
			contentActiveDays7++
		}
	}

	var dominant contract.UsageCategory
	if contentActiveDays7 >= dominantMinActiveDays && contentTotalMs7 >= dominantMinContentMs {
		var bestCat contract.UsageCategory
		var bestMs int64
		for _, cat := range contentUsageCategories {
			if ms := contentTotals[cat]; ms > bestMs {
				bestMs = ms
				bestCat = cat
			}
		}
		if bestMs*100 >= contentTotalMs7*dominantShareThreshold {
			dominant = bestCat
		}
	}

	return &contract.UsageSummary{
		TodayTotalMs:       todayTotal,
		TodayByCategory:    todayByCat,
		Last7DaysAvgMs:     total7 / 7,
		Last7Days:          last7,
		Last30Days:         last30,
		ContentActiveDays7: contentActiveDays7,
		ContentTotalMs7:    contentTotalMs7,
		DominantCategory7:  dominant,
	}, nil
}

func isValidUsageCategory(c contract.UsageCategory) bool {
	for _, candidate := range allUsageCategories {
		if c == candidate {
			return true
		}
	}
	return false
}
