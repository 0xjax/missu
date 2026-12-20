package app.missu.ui.player

import android.content.Context
import android.media.AudioManager
import android.util.Log
import android.view.KeyEvent
import androidx.annotation.OptIn
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.dp
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.compose.ui.layout.ContentScale
import androidx.media3.ui.compose.ContentFrame
import androidx.media3.ui.compose.SURFACE_TYPE_TEXTURE_VIEW
import androidx.media3.ui.compose.material3.PlayerDefaults
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import app.missu.R
import app.missu.data.api.LocalAppDependencies
import app.missu.data.api.SourceConfig
import app.missu.data.model.SeekPreviewSpec
import app.missu.data.store.SettingsStore
import app.missu.data.video.VideoQualityOption
import app.missu.ui.components.HardwareKeyHandler
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val TAG = "MissavPlayer"
private const val AUTO_HIDE_MS = 3_000L

private const val SEEK_STEP_MS = 10_000L
private const val PROGRESS_REPORT_MS = 5_000L

/** 连击窗口：只有同侧的两次点击才当成一次双击（对齐 legacy 的 `TAP_CHAIN_WINDOW`）。 */
private const val TAP_CHAIN_MS = 350L

/** 累加窗口：同方向连续双击在这个窗口内累加，提示里显示累计值（legacy 的 `SEEK_ACCUMULATE_WINDOW`）。 */
private const val SEEK_ACCUMULATE_MS = 900L

/** 双击 seek 提示的停留时长（legacy 的 `HINT_VISIBLE`）。 */
private const val SEEK_HINT_MS = 700L

/** seek 之后的静默窗口：这段时间内不认播放器报的 paused（legacy 是 600ms）。 */
private const val SEEK_SETTLE_MS = 600L

/** 长按方向键连续快进时的合批间隔，避免高频取消网络分段请求。 */
private const val SEEK_REPEAT_COALESCE_MS = 120L

/**
 * 中间那块「无双击语义」的区域占比（居中，左右各占剩下的部分做 seek）。
 *
 * NOTE: 中间**没有**双击动作，所以单击可以**立即**显隐控件、不用等 350ms 去和双击区分。
 * 控件一出现，第二次点击自然就落在中间的播放/暂停键上——播放暂停因此不需要额外的双击逻辑，
 * 直接复用了那颗按钮（比另开一套「双击中间 = 播放暂停」更简单，也没有误触 seek 的风险）。
 * WARNING: 严格说只有落在**那颗键上**（比这块区域窄）的第二次点击才会暂停；落在块内键外
 * 只是再收一次控件，不会误触 seek。
 */
private const val TAP_MIDDLE_FRACTION = 0.30f

/**
 * 播放器：ExoPlayer + 官方 Material3 控件（[PlayerOverlay]）。
 *
 * 关键取舍（都是真机踩出来的）：
 * - 画面输出用 TextureView 而不是 SurfaceView：SurfaceView 直接画在窗口最上层，Compose 控件会被盖住。
 * - 「点画面切换控件显隐」由 TextureView 自己的 OnTouchListener 接：interop 出来的 View 会把触摸吃掉，
 *   Compose 层的 clickable 收不到事件。
 * - 数据源必须用 OkHttp：媒体主机对 HttpURLConnection 的 TLS 指纹返回 403。
 * - 播放失败必须显示出来：否则界面只会停在 00:00，看不出原因。
 *
 * TODO: 双击左右快进/快退、亮度音量手势、后台播放。
 */
@OptIn(UnstableApi::class)
@Composable
fun ExoVideoPlayer(
    url: String,
    modifier: Modifier = Modifier,
    // NOTE: 这个目的地还是不是栈顶。返回时它先变 false，用它在**转场开始那一帧**停音频——
    // 等 onDispose 才 release 要晚整整一个转场，用户会听到"画面已经缩回卡片了，声音还在响"。
    active: Boolean = true,
    isFullscreen: Boolean = false,
    onToggleFullscreen: () -> Unit = {},
    initialPositionMs: Long = 0L,
    seekPreview: SeekPreviewSpec? = null,
    referer: String? = SourceConfig.BASE_URL + "/",
    qualities: List<VideoQualityOption> = emptyList(),
    onPositionReport: ((Long) -> Unit)? = null,
    onDurationAvailable: ((Long) -> Unit)? = null,
    onPlayerAvailable: (Player?) -> Unit = {},
    isFavorite: Boolean = false,
    onToggleFavorite: (() -> Unit)? = null,
    onPreviousEpisode: (() -> String?)? = null,
    onNextEpisode: (() -> String?)? = null,
    // NOTE: 第一帧真正出画。上层（详情页）要靠它决定什么时候撤掉封面：
    // 在它之前容器里必须一直有画面，否则"长大到位"的封面会凭空消失一下。
    onFirstFrameRendered: () -> Unit = {},
    // NOTE: 播放失败也要通知上层。上层的封面画在播放器**之上**，不撤掉的话错误层永远被挡住——
    // 用户只会看到一张虚焦封面和一个永远在转的环。
    onPlaybackFailed: () -> Unit = {},
) {
    val context = LocalContext.current
    val httpClient = LocalAppDependencies.current.httpClient
    val settings = remember(context) { SettingsStore(context.applicationContext) }
    var autoplay by remember { mutableStateOf(settings.autoplay()) }

    var errorMessage by remember { mutableStateOf<String?>(null) }
    var activeUrl by remember(url, qualities) { mutableStateOf(url) }
    var pendingSeekMs by remember(url, qualities) { mutableLongStateOf(initialPositionMs) }
    var desiredPlayWhenReady by remember(url, qualities) { mutableStateOf(autoplay) }
    var controlsVisible by remember(url) { mutableStateOf(!autoplay) }
    var seekDragging by remember { mutableStateOf(false) }
    var isPlaying by remember { mutableStateOf(false) }
    // 原生 ContentFrame 监听视频尺寸并按 ContentScale 布局，不再手工计算 TextureView 尺寸。
    // NOTE: 倍速是**全局设置**，不是本次播放的临时状态：它跟着偏好走，所以每部片的播放器
    // 建起来就按它设好（见下面 player 的 apply）。1.0x 只是没存过值时的默认。
    // 内嵌播放器是否把宽银幕片子裁满框（偏好，见 SettingsStore.fillScreen）。
    var fillScreen by remember { mutableStateOf(settings.fillScreen()) }
    val initialSpeed = remember { settings.playbackSpeed() }
    var speed by remember { mutableFloatStateOf(initialSpeed) }
    var muted by remember { mutableStateOf(false) }
    // NOTE: 播放器设置面板由播放器持有，控件自动隐藏时也不会跟着销毁。
    var settingsOpen by remember { mutableStateOf(false) }
    val audioManager = remember(context) {
        context.applicationContext.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
    }
    val mutedLabel = stringResource(R.string.player_muted)
    val unmutedLabel = stringResource(R.string.player_unmuted)
    val savedLabel = stringResource(R.string.player_saved_hint)
    val unsavedLabel = stringResource(R.string.player_unsaved_hint)
    // NOTE: 控件只在第一帧出画之后才允许出现。加载中就把进度条和播放键摆出来，
    // 等于在"还没有东西可控"的时候先给一堆控件——那正是详情页打开时最脏的一帧。
    var ready by remember(url) { mutableStateOf(false) }
    // NOTE: seek 之后的静默窗口（对齐 legacy 的 `seekingRef`）：seek 会让播放器短暂报 paused，
    // 那是加载不是用户暂停，这段时间内不认它，播放键图标才不会闪。
    var seekingUntil by remember { mutableLongStateOf(0L) }
    val player = remember(referer) {
        ExoPlayer.Builder(context)
            .setMediaSourceFactory(DefaultMediaSourceFactory(mediaDataSourceFactory(httpClient, referer)))
            .setSeekBackIncrementMs(SEEK_STEP_MS)
            .setSeekForwardIncrementMs(SEEK_STEP_MS)
            .build()
            // 播放参数挂在 player 实例上：切集重建时延续当前倍速与静音态。
            .apply {
                setPlaybackSpeed(speed)
                volume = if (muted) 0f else 1f
            }
    }

    // 观看进度上报：每 5 秒一次 + 退出时一次，交给历史存储。
    // NOTE: 必须声明在 DisposableEffect 之前——它的 onDispose 会用到。
    // NOTE: 独立分集切集（如 Hanime1 播放清单）会更换 referer 重建 player；onDispose 必须回调
    // 属于当前 player 创建时的上报闭包，避免把上一集的播放进度误写到新分集头上。
    val reportPosition = rememberUpdatedState<(Long) -> Unit> { position ->
        onPositionReport?.invoke(position)
    }
    val disposeReportPosition = remember(player) { onPositionReport }
    // NOTE: 监听器在 DisposableEffect 里只装一次，回调必须走 rememberUpdatedState 才不会拿到旧 lambda。
    val notifyFirstFrame = rememberUpdatedState { onFirstFrameRendered() }
    val notifyPlaybackFailed = rememberUpdatedState { onPlaybackFailed() }
    val notifyPlayerAvailable = rememberUpdatedState(onPlayerAvailable)
    val notifyDuration = rememberUpdatedState(onDurationAvailable)

    DisposableEffect(player) {
        notifyPlayerAvailable.value(player)
        val listener = object : Player.Listener {
            override fun onPlaybackStateChanged(playbackState: Int) {
                if (playbackState == Player.STATE_READY) {
                    val durationMs = player.duration
                    if (durationMs != C.TIME_UNSET && durationMs > 0L) {
                        notifyDuration.value?.invoke(durationMs)
                    }
                }
            }

            override fun onIsPlayingChanged(playing: Boolean) {
                // WARNING: seek 窗口内播放器报的 paused 是加载、不是用户暂停——忽略它，
                // 否则双击快进快退时播放键会闪一下 ▶（对齐 legacy 的 seekingRef）。
                if (!playing && System.currentTimeMillis() < seekingUntil) return
                isPlaying = playing
                // NOTE: 这里**不**点亮控件层。控件显隐只由用户操作驱动（按自动播放决定初始态
                // + 3 秒自动隐藏 + 单击唤出），否则 seek/缓冲引起的 false→true 会把整层控件唤出来。
            }

            override fun onRenderedFirstFrame() {
                ready = true
                val durationMs = player.duration
                if (durationMs != C.TIME_UNSET && durationMs > 0L) {
                    notifyDuration.value?.invoke(durationMs)
                }
                notifyFirstFrame.value()
            }

            override fun onPlayerError(error: PlaybackException) {
                Log.e(TAG, "playback failed: ${error.errorCodeName} / ${error.message}", error)
                errorMessage = "${error.errorCodeName}: ${error.message}"
                notifyPlaybackFailed.value()
            }
        }
        player.addListener(listener)
        onDispose {
            disposeReportPosition?.invoke(player.currentPosition)
            notifyPlayerAvailable.value(null)
            player.removeListener(listener)
            player.release()
        }
    }

    // NOTE: 自动播放关掉时仍然 `prepare()`——首帧与初始控件照常显示，只是停在暂停态；
    // 自动播放时初始控件隐藏，避免进入页面后调节进度时持续遮挡画面。
    LaunchedEffect(player, activeUrl) {
        errorMessage = null
        player.setMediaItem(MediaItem.fromUri(activeUrl))
        player.prepare()
        // 继续播放或切画质续播：接着上次的位置。
        if (pendingSeekMs > 0) player.seekTo(pendingSeekMs)
        player.playWhenReady = desiredPlayWhenReady
    }

    LaunchedEffect(player) {
        while (true) {
            delay(PROGRESS_REPORT_MS)
            if (player.isPlaying) reportPosition.value(player.currentPosition)
        }
    }

    // 离开栈顶或应用进入后台都暂停；只恢复由这类中断暂停的播放，不替用户重新按下播放键。
    var pausedByInterruption by remember { mutableStateOf(false) }
    fun pauseForInterruption() {
        if (player.playWhenReady) {
            player.playWhenReady = false
            pausedByInterruption = true
        }
    }

    fun resumeAfterInterruption() {
        if (pausedByInterruption && active) {
            pausedByInterruption = false
            player.playWhenReady = true
        }
    }

    LaunchedEffect(active) {
        if (active) resumeAfterInterruption() else pauseForInterruption()
    }

    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(player, lifecycleOwner, active) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_STOP -> pauseForInterruption()
                Lifecycle.Event.ON_START -> resumeAfterInterruption()
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    // 播放中 3 秒无操作隐藏控件；设置面板与进度拖动期间都不能隐藏。
    LaunchedEffect(controlsVisible, isPlaying, settingsOpen, seekDragging) {
        if (controlsVisible && isPlaying && !settingsOpen && !seekDragging) {
            delay(AUTO_HIDE_MS)
            controlsVisible = false
        }
    }

    // 双击快进/快退（对齐 legacy）：同侧两次点击在 350ms 内算一次双击；同方向连续双击在 900ms
    // 内累加（提示显示累计值）。单击要延后 350ms 才显隐控件——否则每次双击都会顺带把控件切一次。
    val scope = rememberCoroutineScope()
    var seekHintSeconds by remember { mutableStateOf<Int?>(null) }
    var statusHint by remember { mutableStateOf<String?>(null) }
    val tapState = remember(player, activeUrl) { TapState() }
    var toggleJob by remember { mutableStateOf<Job?>(null) }
    var hintJob by remember { mutableStateOf<Job?>(null) }
    var seekCommitJob by remember { mutableStateOf<Job?>(null) }
    var statusHintJob by remember { mutableStateOf<Job?>(null) }

    LaunchedEffect(player, activeUrl) {
        seekCommitJob?.cancel()
        seekCommitJob = null
    }

    fun showStatusHint(text: String) {
        statusHint = text
        statusHintJob?.cancel()
        statusHintJob = scope.launch {
            delay(900L)
            statusHint = null
        }
    }

    fun clampTargetPositionMs(rawMs: Long): Long {
        val durationMs = player.duration
        return if (durationMs != C.TIME_UNSET && durationMs > 0L) {
            rawMs.coerceIn(0L, durationMs)
        } else {
            rawMs.coerceAtLeast(0L)
        }
    }

    fun seekByDeltaSeconds(deltaSeconds: Int, coalesce: Boolean = false) {
        if (deltaSeconds == 0) return
        val direction = if (deltaSeconds > 0) 1 else -1
        val now = System.currentTimeMillis()
        val sameChain = tapState.seekDirection == direction && now - tapState.lastSeekAt < SEEK_ACCUMULATE_MS
        val basePositionMs = if (tapState.pendingSeekTargetMs != null && now - tapState.lastSeekAt < SEEK_ACCUMULATE_MS) {
            tapState.pendingSeekTargetMs!!
        } else {
            player.currentPosition.coerceAtLeast(0L)
        }
        val targetMs = clampTargetPositionMs(basePositionMs + deltaSeconds * 1_000L)
        tapState.pendingSeekTargetMs = targetMs
        tapState.seekTotal = if (sameChain) {
            tapState.seekTotal + abs(deltaSeconds)
        } else {
            abs(deltaSeconds)
        }
        tapState.seekDirection = direction
        tapState.lastSeekAt = now
        seekingUntil = now + SEEK_SETTLE_MS

        seekCommitJob?.cancel()
        if (coalesce) {
            seekCommitJob = scope.launch {
                delay(SEEK_REPEAT_COALESCE_MS)
                player.seekTo(targetMs)
            }
        } else {
            player.seekTo(targetMs)
        }
        // NOTE: 不再唤出控件层——底边那条进度一直可见，双击或键盘快进快退时提示飘一下即可，
        // 观看过程完全不被打断（YouTube 移动端就是这个手感）。
        seekHintSeconds = direction * tapState.seekTotal
        hintJob?.cancel()
        hintJob = scope.launch {
            delay(SEEK_HINT_MS)
            seekHintSeconds = null
            tapState.seekTotal = 0
            tapState.seekDirection = 0
            tapState.pendingSeekTargetMs = null
        }
    }

    fun seekStep(direction: Int, coalesce: Boolean = false) {
        seekByDeltaSeconds(direction * SEEK_STEP_SECONDS, coalesce = coalesce)
    }

    fun applySpeed(value: Float) {
        player.setPlaybackSpeed(value)
        speed = value
        // 立刻落盘：用户在这里改的其实是「以后都按这个速度放」。
        settings.setPlaybackSpeed(value)
        settingsOpen = false
    }

    fun stepSpeed(delta: Int) {
        val currentHundredths = (speed * 100f).roundToInt()
        val currentIndex = SPEEDS.indexOfFirst { (it * 100f).roundToInt() == currentHundredths }
            .takeIf { it >= 0 } ?: SPEEDS.indexOf(1f)
        val nextIndex = (currentIndex + delta).coerceIn(0, SPEEDS.lastIndex)
        val next = SPEEDS[nextIndex]
        applySpeed(next)
        showStatusHint(formatSpeed(next))
    }

    fun togglePlayPause() {
        if (player.playbackState == Player.STATE_ENDED) {
            player.seekTo(0L)
            player.play()
        } else if (player.isPlaying) {
            player.pause()
            controlsVisible = true
        } else {
            player.play()
        }
    }

    fun toggleMute() {
        muted = !muted
        player.volume = if (muted) 0f else 1f
        showStatusHint(if (muted) mutedLabel else unmutedLabel)
    }

    fun handleKeyEvent(event: KeyEvent): Boolean {
        if (!active) return false
        if (event.action != KeyEvent.ACTION_DOWN && event.action != KeyEvent.ACTION_UP) return false
        if (event.isCtrlPressed || event.isAltPressed || event.isMetaPressed) return false
        val isDown = event.action == KeyEvent.ACTION_DOWN
        return when (event.keyCode) {
            KeyEvent.KEYCODE_SPACE,
            KeyEvent.KEYCODE_K,
            KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE -> {
                if (isDown && event.repeatCount == 0) togglePlayPause()
                true
            }

            KeyEvent.KEYCODE_MEDIA_PLAY -> {
                if (isDown && event.repeatCount == 0) player.play()
                true
            }

            KeyEvent.KEYCODE_MEDIA_PAUSE -> {
                if (isDown && event.repeatCount == 0) {
                    player.pause()
                    controlsVisible = true
                }
                true
            }

            KeyEvent.KEYCODE_DPAD_LEFT,
            KeyEvent.KEYCODE_J,
            KeyEvent.KEYCODE_MEDIA_REWIND -> {
                if (isDown) {
                    val coalesce = event.repeatCount > 0
                    if (event.isShiftPressed) {
                        seekByDeltaSeconds(-60, coalesce = coalesce)
                    } else {
                        seekStep(-1, coalesce = coalesce)
                    }
                }
                true
            }

            KeyEvent.KEYCODE_DPAD_RIGHT,
            KeyEvent.KEYCODE_L,
            KeyEvent.KEYCODE_MEDIA_FAST_FORWARD -> {
                if (isDown) {
                    val coalesce = event.repeatCount > 0
                    if (event.isShiftPressed) {
                        seekByDeltaSeconds(60, coalesce = coalesce)
                    } else {
                        seekStep(1, coalesce = coalesce)
                    }
                }
                true
            }

            KeyEvent.KEYCODE_LEFT_BRACKET -> {
                if (isDown) seekByDeltaSeconds(-60, coalesce = event.repeatCount > 0)
                true
            }

            KeyEvent.KEYCODE_RIGHT_BRACKET -> {
                if (isDown) seekByDeltaSeconds(60, coalesce = event.repeatCount > 0)
                true
            }

            KeyEvent.KEYCODE_DPAD_UP -> {
                if (isDown) {
                    audioManager?.adjustStreamVolume(
                        AudioManager.STREAM_MUSIC,
                        AudioManager.ADJUST_RAISE,
                        AudioManager.FLAG_SHOW_UI,
                    )
                }
                true
            }

            KeyEvent.KEYCODE_DPAD_DOWN -> {
                if (isDown) {
                    audioManager?.adjustStreamVolume(
                        AudioManager.STREAM_MUSIC,
                        AudioManager.ADJUST_LOWER,
                        AudioManager.FLAG_SHOW_UI,
                    )
                }
                true
            }

            KeyEvent.KEYCODE_F -> {
                if (isDown && event.repeatCount == 0) onToggleFullscreen()
                true
            }

            KeyEvent.KEYCODE_ESCAPE -> {
                if (isFullscreen) {
                    if (isDown && event.repeatCount == 0) onToggleFullscreen()
                    true
                } else {
                    false
                }
            }

            KeyEvent.KEYCODE_M -> {
                if (isDown && event.repeatCount == 0) toggleMute()
                true
            }

            KeyEvent.KEYCODE_S -> if (!event.isShiftPressed && onToggleFavorite != null) {
                if (isDown && event.repeatCount == 0) {
                    val nextFavorite = !isFavorite
                    onToggleFavorite()
                    showStatusHint(if (nextFavorite) savedLabel else unsavedLabel)
                }
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_N -> if (event.isShiftPressed && onNextEpisode != null) {
                if (isDown && event.repeatCount == 0) {
                    onNextEpisode()?.let(::showStatusHint)
                }
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_P -> if (event.isShiftPressed && onPreviousEpisode != null) {
                if (isDown && event.repeatCount == 0) {
                    onPreviousEpisode()?.let(::showStatusHint)
                }
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_COMMA -> if (event.isShiftPressed) {
                if (isDown && event.repeatCount == 0) stepSpeed(-1)
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_PERIOD -> if (event.isShiftPressed) {
                if (isDown && event.repeatCount == 0) stepSpeed(1)
                true
            } else {
                false
            }

            in KeyEvent.KEYCODE_0..KeyEvent.KEYCODE_9 -> if (!event.isShiftPressed) {
                if (isDown && event.repeatCount == 0) {
                    val durationMs = player.duration
                    if (durationMs != C.TIME_UNSET && durationMs > 0L) {
                        val digit = event.keyCode - KeyEvent.KEYCODE_0
                        seekingUntil = System.currentTimeMillis() + SEEK_SETTLE_MS
                        seekCommitJob?.cancel()
                        tapState.pendingSeekTargetMs = null
                        player.seekTo(durationMs * digit / 10L)
                        showStatusHint("${digit * 10}%")
                    }
                }
                true
            } else {
                false
            }

            else -> false
        }
    }

    // 注册在 Activity 分发层，避免 scrcpy 鼠标点击页面按钮后焦点离开视频框导致按 Space 误点按钮。
    HardwareKeyHandler(enabled = active && !settingsOpen) { event -> handleKeyEvent(event) }

    fun handleTap(x: Float, width: Float) {
        // NOTE: 设置菜单开着时，点画面只是关菜单（YouTube 的行为），不要顺手把控件也切一次。
        if (settingsOpen) {
            settingsOpen = false
            return
        }
        val edge = width * ((1f - TAP_MIDDLE_FRACTION) / 2f)
        // 中间区：没有双击语义，单击**立即**显隐控件。
        if (x >= edge && x <= width - edge) {
            // 清掉两侧可能挂着的延迟 toggle 与连击链，否则跨区连点会「立即切一次 + 0.35s 后再切一次」。
            toggleJob?.cancel()
            toggleJob = null
            tapState.lastTapAt = 0L
            controlsVisible = !controlsVisible
            return
        }
        // 左右两侧：同一侧 350ms 内两次点击 = 双击 seek；单击延后 350ms 再显隐控件。
        val direction = if (x < width / 2f) -1 else 1
        val now = System.currentTimeMillis()
        val chained = now - tapState.lastTapAt < TAP_CHAIN_MS &&
            tapState.lastTapZone == direction
        tapState.lastTapAt = now
        tapState.lastTapZone = direction
        toggleJob?.cancel()
        if (chained) {
            seekStep(direction)
        } else {
            toggleJob = scope.launch {
                delay(TAP_CHAIN_MS)
                controlsVisible = !controlsVisible
            }
        }
    }

    // NOTE: 黑底是**视频层自己的底**：画面按真实比例居中后多出来的部分就是它（横屏时左右两条黑边），
    // 与页面底色无关。竖屏详情页里那个 16:9 的框因此看起来没变，差别只在横屏全屏。
    Box(modifier.background(Color.Black)) {
        // 画面：适应 = 整幅都显示（多出来的地方垫黑）；填充 = 撑满容器，溢出的一边被裁掉。
        // 两种模式在**内嵌和全屏都生效**——容器不一样，规则是同一个。
        ContentFrame(
            player = player,
            modifier = Modifier.fillMaxSize().clipToBounds(),
            surfaceType = SURFACE_TYPE_TEXTURE_VIEW,
            contentScale = if (fillScreen) ContentScale.Crop else ContentScale.Fit,
        )

        // 点击层：单击显隐控件，双击左右半边快进/快退。放在画面之上、控件之下——
        // 控件自己的按钮（播放键、进度条、全屏…）仍然优先命中。
        // NOTE: key 绑定 player 与 activeUrl，切集重建 player 后双击快进不会继续调用已释放的旧实例。
        Box(
            Modifier
                .fillMaxSize()
                .pointerInput(player, activeUrl) {
                    detectTapGestures { offset -> handleTap(offset.x, size.width.toFloat()) }
                },
        )

        PlayerOverlay(
            player = player,
            visible = ready && controlsVisible,
            seekEnabled = ready,
            isPlaying = isPlaying,
            isFullscreen = isFullscreen,
            onSettingsClick = { settingsOpen = !settingsOpen },
            onToggleFullscreen = onToggleFullscreen,
            seekPreview = seekPreview,
            onSeekDraggingChange = { dragging ->
                seekDragging = dragging
                if (dragging) {
                    toggleJob?.cancel()
                    toggleJob = null
                    seekCommitJob?.cancel()
                    seekCommitJob = null
                    tapState.lastTapAt = 0L
                    tapState.pendingSeekTargetMs = null
                    controlsVisible = true
                }
            },
            seekHintSeconds = seekHintSeconds,
            statusHint = statusHint,
        )

        // 设置面板放在控件层之外：控件被自动隐藏时它仍然存在。
        // NOTE: 内嵌和全屏都用同一个**原生** `ModalBottomSheet`（YouTube 的横屏也这么做）；
        // 全屏时抽屉会在自己的窗口里再藏一次系统栏（见 PlayerSettingsSheet 的 immersive）。
        if (settingsOpen) {
            PlayerSettingsSheet(
                speed = speed,
                fill = fillScreen,
                autoplay = autoplay,
                qualities = qualities,
                selectedQualityUrl = activeUrl,
                onQualityChange = { nextUrl ->
                    if (nextUrl != activeUrl) {
                        pendingSeekMs = player.currentPosition.coerceAtLeast(0L)
                        desiredPlayWhenReady = player.playWhenReady
                        activeUrl = nextUrl
                    }
                    settingsOpen = false
                },
                onDismiss = { settingsOpen = false },
                onSpeedChange = { applySpeed(it) },
                onAutoplayChange = { value ->
                    autoplay = value
                    desiredPlayWhenReady = value
                    settings.setAutoplay(value)
                    player.playWhenReady = value
                },
                onFillChange = { value ->
                    // 立刻落盘，但不关面板：用户还要在这里对比两种画面。
                    fillScreen = value
                    settings.setFillScreen(value)
                },
            )
        }

        if (errorMessage != null) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                PlayerDefaults.ErrorOverlay(player = player)
            }
        }
    }
}

/**
 * 连击与累加的记账。
 *
 * NOTE: 这些值只参与判定、不需要触发重组，所以用一个普通类而不是一堆 `mutableStateOf`
 * （对齐 legacy 的 `lastTap` / `lastTapDirection` / `seekState`）。
 */
private class TapState {
    var lastTapAt = 0L
    var lastTapZone = 0
    var lastSeekAt = 0L
    var seekDirection = 0
    var seekTotal = 0
    var pendingSeekTargetMs: Long? = null
}
