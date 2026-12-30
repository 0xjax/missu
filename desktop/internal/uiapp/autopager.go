package uiapp

import (
	"time"

	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// defaultAutoPageCooldown 控制相邻两页自动翻页之间的最小间隔（1.5 秒），降低快速滚底触发源站限流风险。
	defaultAutoPageCooldown = 1500 * time.Millisecond
	// defaultAutoPageRowHeightPx 默认单行卡片高度：当视口外剩余可滚高度 < 单行高度时，
	// 说明最后一行已进入视口（视口外不再存在“最后一行的下一行”），才触发下一页。
	defaultAutoPageRowHeightPx float32 = 220
	// shortPageSettleDelay 等待首帧 GridView 完成尺寸测量后再判定 maxY == 0，避免长列表首帧误判抢跑。
	shortPageSettleDelay = 180 * time.Millisecond
)

// scrollAutoPager 为绑定了 ui.ScrollState 的虚拟化网格/列表提供精准自动翻页与节流冷却：
// - 判据：视口最后一行的“下一行（视口外）”至少有 1 个元素（即 maxY - y >= rowHeight）时不加载；
// - 一旦 maxY - y < rowHeight（最后一行已进入视口或内容不满一屏），自动触发 onLoadMore 补齐，
//   补至视口外至少有一行即停，既不让首屏出现缺口也不额外偷跑多余页面；
// - 首帧 maxY <= 0 时先等待短暂停顿确认真实布局高度，避免长列表在首帧测量前抢跑；
// - 两次自动翻页间隔不足 cooldown（默认 1.5s）时延迟至冷却结束再复查，防止过快触碰限流；
// - 某页返回重复项导致条数未增长时锁定当前条数不再死循环请求；
// - 加载中或翻页失败时不自动重试，交由轻量底栏重试按钮处理。
type scrollAutoPager struct {
	scroll      *ui.ScrollState
	opts        autoPagerOptions
	cooldown    time.Duration
	thresholdPx float32

	c              *ui.Context
	disposed       bool
	lastTriggerAt  time.Time
	lastAttemptCnt int
	cancelPending  func()
}

type autoPagerOptions struct {
	Cooldown    time.Duration
	ThresholdPx float32
	RowHeight   func() float32
	CanLoadMore func() bool
	IsLoading   func() bool
	ItemCount   func() int
	OnLoadMore  func()
}

// newScrollAutoPager 在当前视图生命周期内创建自动翻页控制器并注册响应式滚动监听。
func newScrollAutoPager(opts autoPagerOptions) *scrollAutoPager {
	cd := opts.Cooldown
	if cd <= 0 {
		cd = defaultAutoPageCooldown
	}
	th := opts.ThresholdPx
	if th <= 0 {
		th = defaultAutoPageRowHeightPx
	}

	p := &scrollAutoPager{
		scroll:         ui.NewScrollState(),
		opts:           opts,
		cooldown:       cd,
		thresholdPx:    th,
		c:              ui.Current(),
		lastAttemptCnt: -1,
	}

	ui.OnCleanup(func() {
		p.disposed = true
		p.cancelTimer()
	})

	rowThreshold := func() float32 {
		if opts.RowHeight != nil {
			if h := opts.RowHeight(); h > 0 {
				return h
			}
		}
		return p.thresholdPx
	}

	scheduleAfter := func(wait time.Duration) {
		if p.disposed || p.cancelPending != nil || p.c == nil {
			return
		}
		if wait < 50*time.Millisecond {
			wait = 50 * time.Millisecond
		}
		p.cancelPending = p.c.After(wait, func() {
			p.cancelPending = nil
			if p.disposed {
				return
			}
			p.tryTriggerNow(opts, rowThreshold)
		})
	}

	tryTrigger := func(now time.Time) {
		if p.disposed || opts.OnLoadMore == nil || opts.CanLoadMore == nil || opts.ItemCount == nil {
			return
		}
		if opts.IsLoading != nil && opts.IsLoading() {
			return
		}
		if !opts.CanLoadMore() {
			return
		}
		cnt := opts.ItemCount()
		if cnt <= 0 || cnt == p.lastAttemptCnt {
			return
		}
		y := p.scroll.Y()
		maxY := p.scroll.MaxY()
		thPx := rowThreshold()

		// 视口外仍存在完整下一行（remaining >= 单行高度）：停止加载，绝不多拉多余页面。
		if maxY > 0 && maxY-y >= thPx {
			return
		}

		// 计算仍需等待的冷却时间；若 maxY <= 0 则至少等待 shortPageSettleDelay 以确认首帧测量完成。
		var wait time.Duration
		if !p.lastTriggerAt.IsZero() {
			if elapsed := now.Sub(p.lastTriggerAt); elapsed < p.cooldown {
				wait = p.cooldown - elapsed
			}
		}
		if maxY <= 0 && wait < shortPageSettleDelay {
			wait = shortPageSettleDelay
		}
		if wait > 0 {
			scheduleAfter(wait)
			return
		}

		p.cancelTimer()
		p.lastTriggerAt = now
		p.lastAttemptCnt = cnt
		opts.OnLoadMore()
	}

	// 监听滚动位置、最大可滚高度以及翻页状态变化：当视口外不再有下一行时自动触发下一页。
	ui.Effect(func() {
		_ = p.scroll.Y()
		_ = p.scroll.MaxY()
		_ = opts.CanLoadMore()
		if opts.IsLoading != nil {
			_ = opts.IsLoading()
		}
		_ = opts.ItemCount()
		if opts.RowHeight != nil {
			_ = opts.RowHeight()
		}
		if p.c == nil || p.disposed {
			return
		}
		// NOTE: 通过 c.Post 脱离 Effect 同步栈再执行状态写入，符合 MyGo 响应式规范。
		p.c.Post(func() {
			ui.Untrack(func() struct{} {
				tryTrigger(time.Now())
				return struct{}{}
			})
		})
	})

	return p
}

func (p *scrollAutoPager) tryTriggerNow(opts autoPagerOptions, rowThreshold func() float32) {
	if p.disposed || opts.OnLoadMore == nil || opts.CanLoadMore == nil || opts.ItemCount == nil {
		return
	}
	ui.Untrack(func() struct{} {
		if opts.IsLoading != nil && opts.IsLoading() {
			return struct{}{}
		}
		if !opts.CanLoadMore() {
			return struct{}{}
		}
		cnt := opts.ItemCount()
		if cnt <= 0 || cnt == p.lastAttemptCnt {
			return struct{}{}
		}
		y := p.scroll.Y()
		maxY := p.scroll.MaxY()
		thPx := rowThreshold()
		if maxY > 0 && maxY-y >= thPx {
			return struct{}{}
		}
		p.lastTriggerAt = time.Now()
		p.lastAttemptCnt = cnt
		opts.OnLoadMore()
		return struct{}{}
	})
}

func (p *scrollAutoPager) cancelTimer() {
	if p.cancelPending != nil {
		p.cancelPending()
		p.cancelPending = nil
	}
}

// Reset 在切源、改筛选、重搜或手动刷新时重置冷却记录并回到列表顶部。
func (p *scrollAutoPager) Reset() {
	p.cancelTimer()
	p.lastAttemptCnt = -1
	p.scroll.ScrollTo(0, 0)
}

// ResetAttempt 仅解除“同条数防重入”锁定（例如用户点击错误重试后）。
func (p *scrollAutoPager) ResetAttempt() {
	p.cancelTimer()
	p.lastAttemptCnt = -1
}

// ScrollState 返回供 GridView / List / ScrollView 绑定 TrackScroll 的滚动状态句柄。
func (p *scrollAutoPager) ScrollState() *ui.ScrollState {
	return p.scroll
}

// renderAutoPageFooter 以底端居中悬浮胶囊渲染「翻页出错需重试」与「加载下一页中」，
// 必须放置在列表主容器 ui.Box() 内部末尾，避免流内撑高/回缩导致的列表跳动（0 CLS）。
func (a *App) renderAutoPageFooter(
	loading func() bool,
	hasItems func() bool,
	loadMoreErr func() string,
	visible func() bool,
	onRetry func(),
) {
	overlayWrap := s.Of(
		s.Position(s.Absolute), s.Bottom(12), s.Left(0), s.Right(0),
		s.Align(s.Center), s.Justify(s.Center),
	)
	pillStyle := s.Of(
		s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(6, 14), s.Radius(18),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	ui.Show(func() bool {
		if visible != nil && !visible() {
			return false
		}
		return loadMoreErr != nil && loadMoreErr() != ""
	}, func() {
		ui.Row().Style(overlayWrap).Children(func() {
			ui.Row().Style(pillStyle, s.Gap(10)).Children(func() {
				ui.Text(loadMoreErr).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
				renderTonalBtn(a.trBind("common_retry"), icons.Refresh(), onRetry, s.Height(28), s.Padding(0, 12))
			})
		})
	}, func() {
		ui.Show(func() bool {
			if visible != nil && !visible() {
				return false
			}
			return loading != nil && loading() && hasItems != nil && hasItems()
		}, func() {
			ui.Row().Style(overlayWrap).Children(func() {
				ui.Row().Style(pillStyle).Children(func() {
					ui.Spinner().Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
					ui.Text(a.loadingTextBind()).Style(stMuted)
				})
			})
		})
	})
}
