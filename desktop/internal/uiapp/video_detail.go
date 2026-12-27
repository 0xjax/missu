package uiapp

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/internal/theme"
	"app.missu/desktop/internal/webviewhost"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) externalPlayerLabel() string {
	return a.externalPlayerLabelLang(a.currentLang())
}

func (a *App) externalPlayerLabelLang(lang string) string {
	switch lang {
	case i18n.LangZhHans:
		return "外部播放器"
	case i18n.LangZhHant:
		return "外部播放器"
	case i18n.LangJA:
		return "外部プレーヤー"
	default:
		return "External player"
	}
}

func localizedAutoplayOnOff(lang string) (on, off string) {
	switch lang {
	case i18n.LangZhHans:
		return "开启", "关闭"
	case i18n.LangZhHant:
		return "開啟", "關閉"
	case i18n.LangJA:
		return "オン", "オフ"
	default:
		return "On", "Off"
	}
}

// baseVideoCode 剥除 MissAV 站点附加在番号尾部的版本后缀，用于跨版本搜索（对齐 Android DetailInfo.kt）。
func baseVideoCode(code string) string {
	suffixes := []string{"-uncensored-leak", "-chinese-subtitle", "-english-subtitle"}
	res := strings.TrimSpace(code)
	for {
		lower := strings.ToLower(res)
		matched := false
		for _, suf := range suffixes {
			if len(res) > len(suf) && strings.HasSuffix(lower, suf) {
				res = res[:len(res)-len(suf)]
				matched = true
				break
			}
		}
		if !matched {
			return res
		}
	}
}

func searchableVideoCode(valueText, videoID string) string {
	vb := baseVideoCode(valueText)
	ib := baseVideoCode(videoID)
	if vb == "" || ib == "" {
		return ""
	}
	if strings.EqualFold(vb, ib) {
		return vb
	}
	return ""
}

func (a *App) localizedVideoMetaLabel(key string) string {
	switch key {
	case "publisher":
		return a.tr("video_meta_publisher")
	case "quality", "画质":
		return a.tr("video_meta_quality")
	case "release_date":
		return a.tr("video_meta_release_date")
	case "views":
		return a.tr("video_meta_views")
	case "source", "来源":
		return a.tr("video_meta_source")
	default:
		return key
	}
}

func (a *App) rememberCredentialsLabel() string {
	switch a.currentLang() {
	case i18n.LangZhHans:
		return "记住登录凭据（本机加密保存）"
	case i18n.LangZhHant:
		return "記住登入憑證（本機加密儲存）"
	case i18n.LangJA:
		return "認証情報を記憶（ローカル暗号化保存）"
	default:
		return "Remember credentials (encrypted locally)"
	}
}

type unifiedVideoDetail struct {
	Source       contract.VideoSourceID
	ID           string
	Title        string
	CoverURL     string
	CoverReferer string
	Duration     string
	Publisher    string
	Description  string
	Tags         []string
	Info         []contract.DetailInfoRow
	Metadata     []contract.MetadataPair
	Episodes     []contract.VideoEpisode
	PlaybackURL  string
	Referer      string
	Qualities    []contract.VideoQualityOption
	SeekPreview  *contract.SeekPreviewSpec
	InternalID   string
	Saved        bool
}

// renderVideoDetailView 渲染影片详情双栏页（左 58% WebView2 HLS/MP4 播放器 + 控条 + ±1m/±10m 快进条；右 42% 动作/信息/选集/梗概）。
func (a *App) renderVideoDetailView(sourceID contract.VideoSourceID, videoID, fallbackTitle string) {
	detailSig := ui.NewSignalFunc[*unifiedVideoDetail](nil, func(x, y *unifiedVideoDetail) bool { return x == y })
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	savedSig := ui.NewSignal(false)
	favErrSig := ui.NewSignal("")
	playingSig := ui.NewSignal(false)
	mutedSig := ui.NewSignal(false)
	posMsSig := ui.NewSignal[int64](0)
	durMsSig := ui.NewSignal[int64](0)
	seekPanelOpen := ui.NewSignal(false)
	activeEpisodeID := ui.NewSignal("")
	currentPlayURL := ui.NewSignal("")
	currentPlayReferer := ui.NewSignal("")
	epSwitching := ui.NewSignal(false)
	playlistModalOpen := ui.NewSignal(false)
	videoPlaylists := ui.NewSignalFunc([]contract.VideoPlaylist{}, func(_, _ []contract.VideoPlaylist) bool { return false })
	playlistsLoading := ui.NewSignal(false)
	playlistsErr := ui.NewSignal("")
	playlistPendingKey := ui.NewSignal("")
	playerErr := ui.NewSignal("")

	reqCtx, cancelReq := context.WithCancel(context.Background())
	var epMu sync.Mutex
	var epCancel context.CancelFunc
	cancelEpisodeReq := func() {
		epMu.Lock()
		prev := epCancel
		epCancel = nil
		epMu.Unlock()
		if prev != nil {
			prev()
		}
	}
	ui.OnCleanup(func() {
		cancelEpisodeReq()
		cancelReq()
	})

	var toggleFavorite func()
	var switchEpisode func(ep contract.VideoEpisode)
	var stepEpisode func(delta int)

	// 嵌入式 HLS/MP4 播放器宿主
	var playerHost *webviewhost.PlayerHost
	playerHost = webviewhost.NewPlayerHost(webviewhost.PlayerCallbacks{
		OnFirstFrame: func(durationMs int64) {
			a.postUI(func() {
				playerErr.Set("")
				if durationMs > 0 {
					durMsSig.Set(durationMs)
				}
			})
		},
		OnDuration: func(durationMs int64) {
			a.postUI(func() {
				if durationMs > 0 {
					durMsSig.Set(durationMs)
				}
			})
		},
		OnPlayingChanged: func(playing bool) {
			a.postUI(func() {
				playingSig.Set(playing)
				if playing {
					playerErr.Set("")
				}
			})
		},
		OnMutedChanged: func(muted bool) {
			a.postUI(func() { mutedSig.Set(muted) })
		},
		OnSpeedChanged: func(speed float64) {
			a.postUI(func() {
				a.updateSettings(func(st *store.AppSettings) { st.PlaybackSpeed = speed })
			})
		},
		OnFillChanged: func(fill bool) {
			a.postUI(func() {
				a.updateSettings(func(st *store.AppSettings) { st.FillScreen = fill })
			})
		},
		OnAutoplayChanged: func(autoplay bool) {
			a.postUI(func() {
				a.updateSettings(func(st *store.AppSettings) { st.Autoplay = autoplay })
			})
		},
		OnToggleFavorite: func() {
			a.postUI(func() {
				if toggleFavorite != nil {
					toggleFavorite()
				}
			})
		},
		OnPreviousEpisode: func() {
			a.postUI(func() {
				if stepEpisode != nil {
					stepEpisode(-1)
				}
			})
		},
		OnNextEpisode: func() {
			a.postUI(func() {
				if stepEpisode != nil {
					stepEpisode(1)
				}
			})
		},
		OnProgress: func(positionMs, durationMs int64, playing bool) {
			a.postUI(func() {
				posMsSig.Set(positionMs)
				if durationMs > 0 {
					durMsSig.Set(durationMs)
				}
				playingSig.Set(playing)
			})
			if d := detailSig.Peek(); d != nil && a.eng != nil && a.eng.Store != nil && positionMs > 3000 {
				_ = a.eng.Store.RecordVideoHistory(contract.VideoHistoryEntry{
					ID:           d.ID,
					SourceID:     string(d.Source),
					Title:        d.Title,
					ThumbnailURL: d.CoverURL,
					Duration:     d.Duration,
					PositionMs:   positionMs,
					EpisodeID:    activeEpisodeID.Peek(),
				})
			}
		},
		OnToggleFullscreen: func(fs bool) {
			a.postUI(func() { a.setVideoFullscreen(fs) })
		},
		OnCodecError: func(perr webviewhost.PlayerError) {
			a.postUI(func() { playerErr.Set(perr.Message) })
		},
		OnError: func(perr webviewhost.PlayerError) {
			a.postUI(func() { playerErr.Set(perr.Message) })
		},
	}, webviewhost.PlayerHostOptions{})

	// 宿主全屏状态变更（例如按 Esc 退出）同步回 player.html 图标与样式
	ui.Watch(a.videoFullscreen.Get, func(fs, _ bool) {
		_ = playerHost.SetFullscreenState(fs)
	})

	ui.OnCleanup(func() {
		a.setKeyHook("fullscreen", nil)
		a.setKeyHook("space", nil)
		a.setKeyHook("prev", nil)
		a.setKeyHook("next", nil)
		a.setKeyHook("prev_chapter", nil)
		a.setKeyHook("next_chapter", nil)
		a.setVideoFullscreen(false)
		playerHost.Destroy()
	})

	a.setKeyHook("fullscreen", func() {
		next := !a.videoFullscreen.Peek()
		a.setVideoFullscreen(next)
	})
	a.setKeyHook("space", func() {
		_ = playerHost.TogglePlay()
	})
	a.setKeyHook("prev", func() {
		_ = playerHost.SeekBy(-10_000)
	})
	a.setKeyHook("next", func() {
		_ = playerHost.SeekBy(10_000)
	})
	a.setKeyHook("prev_chapter", func() {
		_ = playerHost.SeekBy(-60_000)
	})
	a.setKeyHook("next_chapter", func() {
		_ = playerHost.SeekBy(60_000)
	})

	loadStream := func(rawURL, referer string, qualities []contract.VideoQualityOption, poster string, seekPrev *contract.SeekPreviewSpec, initPos int64) {
		a.postUI(func() {
			currentPlayURL.Set(rawURL)
			currentPlayReferer.Set(referer)
			playerErr.Set("")
		})
		if strings.TrimSpace(rawURL) == "" || a.eng == nil {
			return
		}
		proxied := a.eng.MediaProxyURL(rawURL, referer, string(sourceID))
		var proxiedQuals []contract.VideoQualityOption
		for _, q := range qualities {
			proxiedQuals = append(proxiedQuals, contract.VideoQualityOption{
				Label: q.Label,
				URL:   a.eng.MediaProxyURL(q.URL, referer, string(sourceID)),
			})
		}
		posterProxy := ""
		if poster != "" {
			posterProxy = a.eng.ImageProxyURL(poster, referer, string(sourceID))
		}
		// 预签 SeekPreview 雪碧图地址，确保附带回环 token、Referer 与源站标识（修复 401/404）
		var proxiedPreview *contract.SeekPreviewSpec
		if seekPrev != nil && len(seekPrev.SpriteURLs) > 0 {
			cp := *seekPrev
			cp.SpriteURLs = make([]string, len(seekPrev.SpriteURLs))
			for i, su := range seekPrev.SpriteURLs {
				cp.SpriteURLs[i] = a.eng.ImageProxyURL(su, referer, string(sourceID))
			}
			proxiedPreview = &cp
		}

		st := a.settings.Peek()
		lang := a.peekLang()
		autoOn, autoOff := localizedAutoplayOnOff(lang)
		accentHex := theme.Lookup(theme.ParseColorSource(st.ColorSource).PaletteKey()).SwatchHex
		_ = playerHost.Load(webviewhost.PlayerConfig{
			SourceURL:         proxied,
			OriginalURL:       rawURL,
			Referer:           referer,
			PosterURL:         posterProxy,
			ProxyImageBase:    a.eng.BaseURL() + "/proxy/image",
			InitialPositionMs: initPos,
			Autoplay:          st.Autoplay,
			Speed:             st.PlaybackSpeed,
			FillCrop:          st.FillScreen,
			AccentColor:       accentHex,
			Qualities:         proxiedQuals,
			SeekPreview:       proxiedPreview,
			Labels: webviewhost.PlayerLabels{
				Quality:      a.trLang(lang, "player_quality"),
				Speed:        a.trLang(lang, "player_speed"),
				Aspect:       a.trLang(lang, "player_aspect"),
				AspectFit:    a.trLang(lang, "player_aspect_fit"),
				AspectFill:   a.trLang(lang, "player_aspect_fill"),
				Autoplay:     a.trLang(lang, "settings_autoplay"),
				AutoplayOn:   autoOn,
				AutoplayOff:  autoOff,
				Muted:        a.trLang(lang, "player_muted"),
				Unmuted:      a.trLang(lang, "player_unmuted"),
				OpenExternal: a.externalPlayerLabelLang(lang),
				Retry:        a.trLang(lang, "common_retry"),
				ErrorTitle:   a.trLang(lang, "common_load_failed"),
			},
		})
	}

	toggleFavorite = func() {
		d := detailSig.Peek()
		if d == nil {
			return
		}
		favErrSig.Set("")
		if d.Source == contract.VideoSourceMissAV {
			if d.InternalID == "" || a.eng == nil || a.eng.Missav == nil {
				favErrSig.Set(a.trPeek("common_load_failed"))
				return
			}
			target := !savedSig.Peek()
			savedSig.Set(target)
			go func() {
				err := a.eng.Missav.WithAuthRetry(context.Background(), func() error {
					return a.eng.Missav.SetSaved(context.Background(), d.InternalID, target)
				})
				a.postUI(func() {
					if err != nil {
						savedSig.Set(!target)
						favErrSig.Set(a.formatUserErrorPeek(err))
						return
					}
					a.remoteSavedLoaded.Set(false)
					a.bumpLibrary()
				})
			}()
		} else if a.eng != nil && a.eng.Store != nil {
			next, _ := a.eng.Store.ToggleVideoFavorite(contract.VideoFavoriteEntry{
				Source: string(d.Source), VideoID: d.ID, Title: d.Title,
				CoverURL: d.CoverURL, CoverReferer: d.CoverReferer, Duration: d.Duration,
			})
			savedSig.Set(next)
			a.bumpLibrary()
		}
	}

	switchEpisode = func(ep contract.VideoEpisode) {
		d := detailSig.Peek()
		if d == nil || a.eng == nil || a.eng.Videos == nil {
			return
		}
		api, ok := a.eng.Videos.Get(d.Source)
		if !ok {
			return
		}
		cancelEpisodeReq()
		epCtx, cancel := context.WithCancel(reqCtx)
		epMu.Lock()
		epCancel = cancel
		epMu.Unlock()

		activeEpisodeID.Set(ep.ID)
		epSwitching.Set(true)
		playerErr.Set("")

		go func() {
			defer func() {
				if epCtx.Err() == nil {
					a.postUI(func() { epSwitching.Set(false) })
				}
			}()

			// 独立分集视频（如 Hanime1 片单内每一集都是独立视频）：重新拉取完整详情、元数据、收藏态与独立续播进度
			if ep.IsStandaloneVideo {
				vd, err := api.GetDetail(epCtx, ep.ID)
				if epCtx.Err() != nil {
					return
				}
				if err != nil {
					a.postUI(func() { playerErr.Set(a.formatUserErrorPeek(err)) })
					return
				}
				var resumePos int64
				isFav := false
				if a.eng.Store != nil {
					if h, ok, _ := a.eng.Store.GetVideoHistory(string(d.Source), vd.ID); ok && h != nil {
						resumePos = h.PositionMs
					}
					isFav, _ = a.eng.Store.IsVideoFavorite(string(d.Source), vd.ID)
				}
				title := strings.TrimSpace(vd.Title)
				if title == "" {
					title = ep.Title
				}
				nextDetail := &unifiedVideoDetail{
					Source:       d.Source,
					ID:           vd.ID,
					Title:        title,
					CoverURL:     vd.CoverURL,
					CoverReferer: vd.CoverReferer,
					Duration:     vd.Duration,
					Publisher:    vd.Publisher,
					Description:  vd.Description,
					Tags:         vd.Tags,
					Metadata:     vd.Metadata,
					Episodes:     vd.Episodes,
					Saved:        isFav,
				}
				if len(nextDetail.Episodes) == 0 {
					nextDetail.Episodes = d.Episodes
				}
				if vd.Playback != nil {
					nextDetail.PlaybackURL = vd.Playback.URL
					nextDetail.Referer = vd.Playback.Referer
					nextDetail.Qualities = vd.Playback.Qualities
				} else if ep.PlaybackURL != "" {
					nextDetail.PlaybackURL = ep.PlaybackURL
				}
				if a.eng.Store != nil {
					_ = a.eng.Store.RecordVideoHistory(contract.VideoHistoryEntry{
						ID: nextDetail.ID, SourceID: string(nextDetail.Source), Title: nextDetail.Title,
						ThumbnailURL: nextDetail.CoverURL, Duration: nextDetail.Duration, PositionMs: resumePos, EpisodeID: ep.ID,
					})
				}
				a.postUI(func() {
					detailSig.Set(nextDetail)
					savedSig.Set(isFav)
					activeEpisodeID.Set(ep.ID)
					a.bumpLibrary()
				})
				loadStream(nextDetail.PlaybackURL, nextDetail.Referer, nextDetail.Qualities, nextDetail.CoverURL, nil, resumePos)
				return
			}

			pb, err := api.ResolveEpisode(epCtx, d.ID, ep)
			if epCtx.Err() != nil {
				return
			}
			playURL := ""
			playRef := d.Referer
			var playQuals []contract.VideoQualityOption
			if err == nil && pb != nil && strings.TrimSpace(pb.URL) != "" {
				playURL = pb.URL
				if pb.Referer != "" {
					playRef = pb.Referer
				}
				playQuals = pb.Qualities
			} else if strings.TrimSpace(ep.PlaybackURL) != "" {
				playURL = ep.PlaybackURL
			} else if err != nil {
				a.postUI(func() { playerErr.Set(a.formatUserErrorPeek(err)) })
				return
			}
			if a.eng.Store != nil {
				_ = a.eng.Store.RecordVideoHistory(contract.VideoHistoryEntry{
					ID: d.ID, SourceID: string(d.Source), Title: d.Title,
					ThumbnailURL: d.CoverURL, Duration: d.Duration, PositionMs: 0, EpisodeID: ep.ID,
				})
			}
			loadStream(playURL, playRef, playQuals, d.CoverURL, nil, 0)
		}()
	}

	stepEpisode = func(delta int) {
		d := detailSig.Peek()
		if d == nil || len(d.Episodes) <= 1 {
			return
		}
		cur := activeEpisodeID.Peek()
		idx := -1
		for i, ep := range d.Episodes {
			if ep.ID == cur {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = 0
		}
		targetIdx := idx + delta
		if targetIdx < 0 || targetIdx >= len(d.Episodes) {
			return
		}
		switchEpisode(d.Episodes[targetIdx])
	}

	fetchDetail := func() {
		if a.eng == nil {
			return
		}
		a.postUI(func() {
			loading.Set(true)
			errMsg.Set("")
		})
		go func() {
			var resumePos int64
			var resumeEp string
			if a.eng.Store != nil {
				if h, ok, _ := a.eng.Store.GetVideoHistory(string(sourceID), videoID); ok && h != nil {
					resumePos = h.PositionMs
					resumeEp = h.EpisodeID
				}
			}

			if sourceID == contract.VideoSourceMissAV {
				md, err := a.eng.Missav.GetVideoDetail(reqCtx, videoID)
				if reqCtx.Err() != nil {
					return
				}
				if err != nil {
					a.postUI(func() {
						loading.Set(false)
						errMsg.Set(a.formatUserErrorPeek(err))
					})
					return
				}
				u := &unifiedVideoDetail{
					Source:       contract.VideoSourceMissAV,
					ID:           md.ID,
					Title:        md.Title,
					CoverURL:     md.ThumbnailURL,
					CoverReferer: "https://missav.ws",
					Duration:     md.Duration,
					Description:  md.Description,
					Info:         md.Info,
					PlaybackURL:  md.PlaybackURL,
					Referer:      md.PageURL,
					SeekPreview:  md.SeekPreview,
					InternalID:   md.InternalID,
					Saved:        md.Saved,
				}
				if a.eng.Store != nil {
					_ = a.eng.Store.RecordVideoHistory(contract.VideoHistoryEntry{
						ID: u.ID, SourceID: string(u.Source), Title: u.Title,
						ThumbnailURL: u.CoverURL, Duration: u.Duration, PositionMs: resumePos,
					})
				}
				a.postUI(func() {
					loading.Set(false)
					detailSig.Set(u)
					savedSig.Set(u.Saved)
					a.bumpLibrary()
				})
				loadStream(u.PlaybackURL, u.Referer, nil, u.CoverURL, u.SeekPreview, resumePos)
				return
			}

			api, ok := a.eng.Videos.Get(sourceID)
			if !ok {
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set(a.trPeek("common_load_failed"))
				})
				return
			}
			vd, err := api.GetDetail(reqCtx, videoID)
			if reqCtx.Err() != nil {
				return
			}
			if err != nil {
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set(a.formatUserErrorPeek(err))
				})
				return
			}
			isFav := false
			if a.eng.Store != nil {
				isFav, _ = a.eng.Store.IsVideoFavorite(string(sourceID), videoID)
			}
			title := strings.TrimSpace(vd.Title)
			if title == "" {
				title = fallbackTitle
			}
			u := &unifiedVideoDetail{
				Source:       sourceID,
				ID:           vd.ID,
				Title:        title,
				CoverURL:     vd.CoverURL,
				CoverReferer: vd.CoverReferer,
				Duration:     vd.Duration,
				Publisher:    vd.Publisher,
				Description:  vd.Description,
				Tags:         vd.Tags,
				Metadata:     vd.Metadata,
				Episodes:     vd.Episodes,
				Saved:        isFav,
			}
			if vd.Playback != nil {
				u.PlaybackURL = vd.Playback.URL
				u.Referer = vd.Playback.Referer
				u.Qualities = vd.Playback.Qualities
			}
			chosenEp := ""
			if len(u.Episodes) > 0 {
				target := u.Episodes[0]
				matched := false
				if resumeEp != "" {
					for _, ep := range u.Episodes {
						if ep.ID == resumeEp {
							target = ep
							matched = true
							break
						}
					}
				}
				if !matched {
					for _, ep := range u.Episodes {
						if ep.ID == vd.ID {
							target = ep
							break
						}
					}
				}
				chosenEp = target.ID
				if u.PlaybackURL == "" {
					if pb, rErr := api.ResolveEpisode(reqCtx, vd.ID, target); rErr == nil && pb != nil && strings.TrimSpace(pb.URL) != "" {
						u.PlaybackURL = pb.URL
						u.Referer = pb.Referer
						u.Qualities = pb.Qualities
					} else if strings.TrimSpace(target.PlaybackURL) != "" {
						u.PlaybackURL = target.PlaybackURL
					}
				}
			}
			if a.eng.Store != nil {
				_ = a.eng.Store.RecordVideoHistory(contract.VideoHistoryEntry{
					ID: u.ID, SourceID: string(u.Source), Title: u.Title,
					ThumbnailURL: u.CoverURL, Duration: u.Duration, PositionMs: resumePos, EpisodeID: chosenEp,
				})
			}
			a.postUI(func() {
				loading.Set(false)
				detailSig.Set(u)
				savedSig.Set(isFav)
				activeEpisodeID.Set(chosenEp)
				a.bumpLibrary()
			})
			loadStream(u.PlaybackURL, u.Referer, u.Qualities, u.CoverURL, nil, resumePos)
		}()
	}

	fetchDetail()

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 左侧（58% 或全屏 100%）：嵌入式播放器 + 播放控制条 + ±1m/±10m 进度调节面板
		ui.Column().Style(
			s.Height(s.Fill),
			s.Background(s.Hex("#000000")),
			s.Dynamic(func() s.Attr {
				if a.videoFullscreen.Get() {
					return s.Width(s.Fill)
				}
				return s.Width(s.Percent(58))
			}),
		).Children(func() {
			// WebView2 播放画面（无可用播放地址时展示友好提示）
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Show(func() bool {
					return !loading.Get() && errMsg.Get() == "" && strings.TrimSpace(currentPlayURL.Get()) == "" && !epSwitching.Get()
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
						ui.Icon(icons.Movie()).Style(s.Width(36), s.Height(36), s.TextColor(s.Hex("#999999")))
						ui.Text(a.trBind("detail_no_playback")).Style(s.FontSize(14), s.TextColor(s.Hex("#E5E5E5")))
					})
				}, func() {
					playerHost.Element(a.Window())
				})
			})

			// 播放器错误提示（支持一键唤起外部播放器 mpv/系统默认）
			ui.Show(func() bool { return playerErr.Get() != "" }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Background(s.RGBA(180, 40, 40, 0.85))).Children(func() {
					ui.Text(playerErr).Style(s.FontSize(12.5), s.TextColor(s.Hex("#FFFFFF")), s.SingleLine(true))
					renderMediaPillBtn(func() string { return a.externalPlayerLabel() }, func() {
						if urlStr := currentPlayURL.Peek(); urlStr != "" {
							ref := currentPlayReferer.Peek()
							go func() { _ = platform.OpenExternalPlayerWithHeaders(urlStr, ref, "") }()
						}
					})
				})
			})

			// 底部媒体控制条（全屏时隐藏，将 100% 画面交给 player.html 的自动隐退叠加控件）
			ui.Show(func() bool { return !a.videoFullscreen.Get() }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Background(s.RGBA(0, 0, 0, 0.82))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							renderMediaIconBtn(
								func() *ui.SVG {
									if playingSig.Get() {
										return icons.Pause()
									}
									return icons.PlayArrow()
								},
								20,
								func() string {
									if playingSig.Get() {
										return a.tr("player_pause")
									}
									return a.tr("player_play")
								},
								func() string {
									if playingSig.Get() {
										return a.tr("player_pause")
									}
									return a.tr("player_play")
								},
								func() { _ = playerHost.TogglePlay() },
							)
							renderMediaIconBtn(
								func() *ui.SVG {
									if mutedSig.Get() {
										return icons.VolumeOff()
									}
									return icons.VolumeUp()
								},
								18,
								func() string {
									if mutedSig.Get() {
										return a.tr("player_muted")
									}
									return a.tr("player_unmuted")
								},
								func() string {
									if mutedSig.Get() {
										return a.tr("player_muted")
									}
									return a.tr("player_unmuted")
								},
								func() {
									next := !mutedSig.Peek()
									mutedSig.Set(next)
									_ = playerHost.SetMuted(next)
								},
							)
							ui.Text(func() string {
								return formatPlaybackClock(posMsSig.Get()) + " / " + formatPlaybackClock(durMsSig.Get())
							}).Style(s.FontSize(12), s.TextColor(s.Hex("#E5E5E5")))
						})

						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							// ±1m / ±10m 快进面板展开开关
							renderMediaPillBtn("±1m / ±10m", func() {
								seekPanelOpen.Set(!seekPanelOpen.Peek())
							}, s.Height(28))

							// 外部播放器（H.265 硬解兜底，始终打开当前活跃分集流）
							renderMediaIconBtn(
								icons.OpenInNew(),
								18,
								func() string { return a.externalPlayerLabel() },
								func() string { return a.externalPlayerLabel() },
								func() {
									if urlStr := currentPlayURL.Peek(); urlStr != "" {
										ref := currentPlayReferer.Peek()
										go func() { _ = platform.OpenExternalPlayerWithHeaders(urlStr, ref, "") }()
									}
								},
							)

							// 全屏切换
							renderMediaIconBtn(
								icons.Fullscreen(),
								19,
								a.trBind("player_fullscreen"),
								a.trBind("player_fullscreen"),
								func() {
									a.setVideoFullscreen(true)
								},
							)
						})
					})

					// 可展开的 ±1m / ±10m 四档快进快退条
					ui.Show(seekPanelOpen, func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(10)).Children(func() {
							seeks := []struct {
								label string
								delta int64
							}{
								{"-10m", -600_000},
								{"-1m", -60_000},
								{"+1m", 60_000},
								{"+10m", 600_000},
							}
							for _, sk := range seeks {
								sk := sk
								renderMediaPillBtn(sk.label, func() {
									_ = playerHost.SeekBy(sk.delta)
								})
							}
						})
					})
				})
			})
		})

		// 右侧（42%，全屏隐藏）：标题 + 收藏/片单动作条 + 8 信息行 + 选集 + 梗概
		ui.Show(func() bool { return !a.videoFullscreen.Get() }, func() {
			ui.ScrollView().Style(
				s.Width(s.Percent(42)), s.Height(s.Fill),
				s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(20, 22), s.Gap(16)).Children(func() {
					ui.Show(func() bool { return errMsg.Get() != "" }, func() {
						renderErrorState(errMsg.Get, a.trBind("common_retry"), fetchDetail)
					}, func() {
						ui.Show(loading, func() {
							ui.Text(fallbackTitle).Style(stCardTitle)
							renderLoadingState(a.loadingTextBind())
						}, func() {
							ui.DynamicOn(func() string {
								if d := detailSig.Get(); d != nil {
									return d.ID
								}
								return ""
							}, func(_ string) {
								d := detailSig.Peek()
								if d == nil {
									return
								}

								// 标题、来源/当前集副标题与动作条（收藏 + 片单）
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									ui.Text(d.Title).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)).Selectable()
									if d.Source != contract.VideoSourceMissAV {
										ui.Text(func() string {
											srcName := domainBadgeText("videos", string(d.Source))
											curID := activeEpisodeID.Get()
											if curID != "" {
												for _, ep := range d.Episodes {
													if ep.ID == curID && ep.Title != "" {
														return srcName + " · " + ep.Title
													}
												}
											}
											return srcName
										}).Style(stMuted, s.SingleLine(true))
									}
								})

								ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
									ui.ButtonBase().Style(stTonalBtn, s.Grow(1)).OnClick(toggleFavorite).Children(func() {
										ui.Icon(func() *ui.SVG {
											if savedSig.Get() {
												return icons.Favorite()
											}
											return icons.FavoriteBorder()
										}).Style(s.Width(18), s.Height(18), s.Shrink(0), s.TextColor(func() s.Color {
											if savedSig.Get() {
												return s.Palette.Accent
											}
											return s.Palette.TextMuted
										}))
										ui.Text(func() string {
											if savedSig.Get() {
												return a.tr("detail_saved")
											}
											return a.tr("detail_save")
										}).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
									})

									if d.Source == contract.VideoSourceMissAV {
										loadVideoPlaylists := func() {
											if a.eng == nil || a.eng.Missav == nil {
												return
											}
											playlistsLoading.Set(true)
											playlistsErr.Set("")
											go func() {
												var pls []contract.VideoPlaylist
												err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
													var callErr error
													// NOTE: GetVideoPlaylists 需传入影片番号 d.ID，而非收藏接口的 numeric InternalID。
													pls, callErr = a.eng.Missav.GetVideoPlaylists(reqCtx, d.ID)
													return callErr
												})
												if reqCtx.Err() != nil {
													return
												}
												a.postUI(func() {
													playlistsLoading.Set(false)
													if err != nil {
														playlistsErr.Set(a.formatUserErrorPeek(err))
														return
													}
													videoPlaylists.Set(pls)
												})
											}()
										}
										renderTonalBtn(
											a.trBind("detail_playlist"),
											icons.PlaylistAdd(),
											func() {
												playlistModalOpen.Set(true)
												loadVideoPlaylists()
											},
											s.Grow(1),
										)
									}
								})

								ui.Show(func() bool { return favErrSig.Get() != "" }, func() {
									ui.Text(favErrSig).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
								})

								// 多集选集列表（影视 / 番剧 / Hanime1，支持独立分集与在途请求取消）
								if len(d.Episodes) > 1 {
									ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(10)).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
											ui.Text(func() string { return fmt.Sprintf("%s (%d)", a.tr("video_episodes_title"), len(d.Episodes)) }).Style(stSectionTitle)
											ui.Show(epSwitching, func() {
												ui.Spinner().Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
											})
										})
										ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
											for _, ep := range d.Episodes {
												ep := ep
												renderTonalOption(
													ep.Title,
													func() bool { return activeEpisodeID.Get() == ep.ID },
													func() { switchEpisode(ep) },
													s.Height(30), s.Padding(0, 12),
												)
											}
										})
									})
								}

								// MissAV 8 行结构化信息块（路径直达对应列表，番号剥除版本后缀搜多版本）
								if len(d.Info) > 0 {
									ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
										for _, row := range d.Info {
											row := row
											ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
												ui.Text(row.Label+":").Style(stMuted, s.Shrink(0))
												for _, val := range row.Values {
													val := val
													if val.Path != "" {
														ui.Text(val.Text).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer)).
															OnClick(func() {
																a.pushRoute(Route{
																	Kind:     RouteVideoBrowse,
																	Category: string(contract.VideoCategoryAdult),
																	SourceID: string(contract.VideoSourceMissAV),
																	ListPath: val.Path,
																	Title:    val.Text,
																})
															})
													} else if code := searchableVideoCode(val.Text, d.ID); code != "" {
														ui.Text(val.Text).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer)).
															OnClick(func() {
																a.pushRoute(Route{
																	Kind:     RouteVideoBrowse,
																	Category: string(contract.VideoCategoryAdult),
																	SourceID: string(contract.VideoSourceMissAV),
																	Query:    code,
																	Title:    code,
																})
															})
													} else {
														ui.Text(val.Text).Style(s.FontSize(13), s.TextColor(s.Palette.Text)).Selectable()
													}
												}
											})
										}
									})
								}

								// 非 MissAV 元数据与可点击标签/发布者（绑定当前源并走 SearchTag）
								if d.Publisher != "" || len(d.Metadata) > 0 || len(d.Tags) > 0 {
									ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
										if d.Publisher != "" {
											ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
												ui.Text(a.trBind("video_meta_publisher")).Style(stMuted)
												ui.Text(d.Publisher).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer)).
													OnClick(func() {
														cat := contract.VideoCategoryMoviesTV
														if m, ok := contract.VideoSourceByID(d.Source); ok {
															cat = m.Category
														}
														a.pushRoute(Route{
															Kind:     RouteVideoBrowse,
															Category: string(cat),
															SourceID: string(d.Source),
															Tag:      d.Publisher,
															Title:    d.Publisher,
														})
													})
											})
										}
										for _, mp := range d.Metadata {
											mp := mp
											ui.Row().Style(s.Gap(6)).Children(func() {
												ui.Text(func() string { return a.localizedVideoMetaLabel(mp.Key) + ":" }).Style(stMuted)
												ui.Text(mp.Value).Style(s.FontSize(13))
											})
										}
										if len(d.Tags) > 0 {
											ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
												for _, tag := range d.Tags {
													tag := tag
													renderTonalOption(tag, nil, func() {
														cat := contract.VideoCategoryMoviesTV
														if m, ok := contract.VideoSourceByID(d.Source); ok {
															cat = m.Category
														}
														a.pushRoute(Route{
															Kind:     RouteVideoBrowse,
															Category: string(cat),
															SourceID: string(d.Source),
															Tag:      tag,
															Title:    tag,
														})
													}, s.Height(28), s.Padding(0, 10))
												}
											})
										}
									})
								}

								// 完整剧情梗概（对齐 DESIGN.md：底部完整展示，不截断）
								if strings.TrimSpace(d.Description) != "" {
									ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(6)).Children(func() {
										ui.Text(d.Description).Style(s.FontSize(13.5), s.LineHeight(1.65), s.TextColor(s.Palette.TextMuted)).Selectable()
									})
								}
							})
						})
					})
				})
			})
		})
	})

	// 加入片单弹窗（MissAV 专属：含加载/错误/重试与单项防重点击锁）
	ui.Dialog(playlistModalOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(420), s.MaxWidth(s.Percent(92)))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.trBind("detail_add_to_playlist")).Style(stCardTitle)
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { playlistModalOpen.Set(false) })
		})
		ui.Show(playlistsLoading, func() {
			renderLoadingState(a.loadingTextBind())
		}, func() {
			ui.Show(func() bool { return playlistsErr.Get() != "" }, func() {
				renderErrorState(playlistsErr.Get, a.trBind("common_retry"), func() {
					d := detailSig.Peek()
					if d == nil || a.eng == nil || a.eng.Missav == nil {
						return
					}
					playlistsLoading.Set(true)
					playlistsErr.Set("")
					go func() {
						var pls []contract.VideoPlaylist
						err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
							var callErr error
							pls, callErr = a.eng.Missav.GetVideoPlaylists(reqCtx, d.ID)
							return callErr
						})
						if reqCtx.Err() != nil {
							return
						}
						a.postUI(func() {
							playlistsLoading.Set(false)
							if err != nil {
								playlistsErr.Set(a.formatUserErrorPeek(err))
								return
							}
							videoPlaylists.Set(pls)
						})
					}()
				})
			}, func() {
				ui.Show(func() bool { return len(videoPlaylists.Get()) == 0 }, func() {
					ui.Text(a.trBind("detail_no_playlists")).Style(stMuted)
				}, func() {
					ui.Column().Style(stGroupSurface).Children(func() {
						ui.For(videoPlaylists, func(p contract.VideoPlaylist) string { return p.Key }, func(p contract.VideoPlaylist) {
							pl := p
							ui.Row().Style(stGroupRow, s.Padding(10, 14)).OnClick(func() {
								d := detailSig.Peek()
								if d == nil || playlistPendingKey.Peek() != "" {
									return
								}
								playlistPendingKey.Set(pl.Key)
								targetAdded := !pl.Added
								go func() {
									err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
										return a.eng.Missav.SetPlaylistMembership(reqCtx, d.ID, pl.Key, targetAdded)
									})
									var refreshed []contract.VideoPlaylist
									if err == nil {
										refreshed, _ = a.eng.Missav.GetVideoPlaylists(reqCtx, d.ID)
									}
									if reqCtx.Err() != nil {
										return
									}
									a.postUI(func() {
										playlistPendingKey.Set("")
										if err != nil {
											playlistsErr.Set(a.formatUserErrorPeek(err))
											return
										}
										if refreshed != nil {
											videoPlaylists.Set(refreshed)
										}
									})
								}()
							}).Children(func() {
								ui.Text(pl.Name).Style(s.FontSize(13.5), s.Grow(1))
								ui.Show(func() bool { return playlistPendingKey.Get() == pl.Key }, func() {
									ui.Spinner().Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
								}, func() {
									if pl.Added {
										ui.Icon(icons.Check()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
									}
								})
							})
						})
					})
				})
			})
		})
	})
}

// renderMissavAccountView 渲染 MissAV 源站账号登录（Windows DPAPI 加密记住凭据）与账号状态页。
// 收藏与片单管理统一由影片库（RouteVideoLibrary）四平级页签承载，此处提供快捷入口避免两套割裂 UI。
func (a *App) renderMissavAccountView() {
	emailSig := ui.NewSignal("")
	passSig := ui.NewSignal("")
	rememberSig := ui.NewSignal(true)
	busySig := ui.NewSignal(false)
	msgSig := ui.NewSignal("")

	submitLogin := func() {
		em := strings.TrimSpace(emailSig.Peek())
		pw := passSig.Peek()
		if em == "" || pw == "" || busySig.Peek() || a.eng == nil {
			return
		}
		busySig.Set(true)
		msgSig.Set("")
		go func() {
			user, err := a.eng.Missav.Login(context.Background(), em, pw)
			if err != nil {
				a.postUI(func() {
					busySig.Set(false)
					msgSig.Set(a.formatUserErrorPeek(err))
				})
				return
			}
			if a.eng.Store != nil {
				_ = a.eng.Store.SetProfile(*user)
			}
			if rememberSig.Peek() && a.paths != nil {
				credProv := platform.NewCredentialsProvider(a.paths)
				_ = credProv.Save(contract.Credentials{Email: em, Password: pw})
			}
			a.postUI(func() {
				busySig.Set(false)
				passSig.Set("")
				a.missavUser.Set(user)
				a.remoteSavedLoaded.Set(false)
				a.bumpLibrary()
			})
		}()
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Padding(24, 32), s.Gap(18)).Children(func() {
			ui.Text(a.trBind("account_title")).Style(stPageTitle)
			ui.Text(a.trBind("settings_missav_account_note")).Style(stMuted)

			ui.Show(func() bool { return a.missavUser.Get() == nil }, func() {
				// 未登录：登录表单（凭据经 Windows DPAPI 加密保存）
				ui.Column().Style(stCard, s.Width(s.Fill), s.MaxWidth(460), s.Gap(12)).Children(func() {
					ui.Text(a.trBind("login_title")).Style(stCardTitle)
					ui.Text(a.trBind("login_subtitle")).Style(stMuted)

					ui.TextInput(emailSig).Placeholder(a.trBind("login_email")).Style(stInput, s.Width(s.Fill))
					ui.TextInput(passSig).
						Password(true).
						Placeholder(a.trBind("login_password")).
						OnSubmit(submitLogin).
						Style(stInput, s.Width(s.Fill))
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Text(func() string { return a.rememberCredentialsLabel() }).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
						renderM3Switch(
							rememberSig.Get,
							func() string { return a.rememberCredentialsLabel() },
							func() { rememberSig.Set(!rememberSig.Peek()) },
						)
					})
					ui.Text(a.trBind("login_cookie_note")).Style(stMuted, s.FontSize(11.5))

					ui.Show(func() bool { return msgSig.Get() != "" }, func() {
						ui.Text(msgSig).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
					})

					renderPrimaryBtn(
						func() string {
							if busySig.Get() {
								return a.tr("login_submitting")
							}
							return a.tr("login_submit")
						},
						nil,
						submitLogin,
						s.Width(s.Fill),
					).Disabled(busySig.Get)
				})
			}, func() {
				// 已登录：资料卡 + 退出登录 + 直达影片库收藏/片单
				ui.Row().Style(stCard, s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Box().Style(
							s.Width(42), s.Height(42), s.Radius(21),
							s.Background(s.Palette.Selection),
							s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
						).Children(func() {
							ui.Text(func() string {
								if u := a.missavUser.Get(); u != nil {
									src := strings.TrimSpace(u.Username)
									if src == "" {
										src = strings.TrimSpace(u.Email)
									}
									if src != "" {
										return strings.ToUpper(string([]rune(src)[0]))
									}
								}
								return "M"
							}).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(func() string {
								if u := a.missavUser.Get(); u != nil {
									if u.Username != "" {
										return u.Username + " (" + u.Email + ")"
									}
									return u.Email
								}
								return ""
							}).Style(stCardTitle, s.SingleLine(true))
							ui.Text(a.trBind("account_logged_in")).Style(stMuted)
						})
					})
					renderDangerBtn(a.trBind("account_logout"), nil, func() {
						go func() {
							if a.eng != nil {
								a.eng.Missav.Logout(context.Background())
								if a.eng.Store != nil {
									_ = a.eng.Store.ClearProfile()
								}
							}
							if a.paths != nil {
								_ = platform.NewCredentialsProvider(a.paths).Clear()
							}
							a.postUI(func() {
								a.missavUser.Set(nil)
								a.clearRemoteSavedCache()
								a.bumpLibrary()
							})
						}()
					})
				})

				// 快捷跳转影片库（收藏 / 片单）
				ui.Column().Style(stGroupSurface).Children(func() {
					ui.Row().Style(stGroupRow, s.Justify(s.SpaceBetween)).OnClick(func() {
						a.pushRoute(Route{Kind: RouteVideoLibrary, SubTab: "saved"})
					}).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(icons.Bookmarks()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
							ui.Text(a.trBind("account_saved")).Style(s.FontSize(14), s.FontWeight(s.Medium))
						})
						ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
					})
					ui.Box().Style(stDivider)
					ui.Row().Style(stGroupRow, s.Justify(s.SpaceBetween)).OnClick(func() {
						a.pushRoute(Route{Kind: RouteVideoLibrary, SubTab: "playlists"})
					}).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(icons.PlaylistPlay()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
							ui.Text(a.trBind("account_playlists")).Style(s.FontSize(14), s.FontWeight(s.Medium))
						})
						ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
					})
				})
			})
		})
	})
}
