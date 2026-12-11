package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlin.math.roundToInt

/** 小说阅读器主题画布。 */
enum class NovelReaderTheme {
    FOLLOW_APP,
    PAPER,
    SEPIA,
    SAGE,
    CHARCOAL,
    AMOLED,
    ;

    companion object {
        fun fromKey(key: String?): NovelReaderTheme =
            entries.firstOrNull { it.name == key } ?: FOLLOW_APP
    }
}

/** 小说换页方式：覆盖翻页 / 左右平移 / 上下滚屏 / 无动画瞬切。 */
enum class NovelPageMode {
    COVER,
    SLIDE,
    SCROLL,
    NONE,
    ;

    companion object {
        fun fromKey(key: String?): NovelPageMode =
            entries.firstOrNull { it.name == key } ?: COVER
    }
}

/** 阅读器屏幕方向偏好：跟随系统 / 锁定竖屏 / 锁定横屏。 */
enum class ReaderOrientation {
    AUTO,
    PORTRAIT,
    LANDSCAPE,
    ;

    companion object {
        fun fromKey(key: String?): ReaderOrientation =
            entries.firstOrNull { it.name == key } ?: AUTO
    }
}

/** 漫画阅读模式：条漫连续竖滚 / 单页左到右 / 日漫右到左。 */
enum class ComicReadMode {
    WEBTOON,
    LTR,
    RTL,
    ;

    companion object {
        fun fromKey(key: String?): ComicReadMode =
            entries.firstOrNull { it.name == key } ?: WEBTOON
    }
}

/** 漫画阅读画布背景色。 */
enum class ComicReaderBackground {
    PURE_BLACK,
    DARK_GRAY,
    WHITE,
    ;

    companion object {
        fun fromKey(key: String?): ComicReaderBackground =
            entries.firstOrNull { it.name == key } ?: PURE_BLACK
    }
}

data class NovelReaderPrefs(
    val theme: NovelReaderTheme = NovelReaderTheme.FOLLOW_APP,
    val pageMode: NovelPageMode = NovelPageMode.COVER,
    val orientation: ReaderOrientation = ReaderOrientation.AUTO,
    val twoColumnInLandscape: Boolean = true,
    val fontSizeSp: Int = 18,
    val lineHeightPercent: Int = 175,
    val paragraphSpacingDp: Int = 16,
    val horizontalPaddingDp: Int = 22,
    val serifFont: Boolean = false,
    val firstLineIndent: Boolean = true,
    val tapTurnPage: Boolean = true,
    val volumeKeyTurn: Boolean = false,
    val keepScreenOn: Boolean = false,
    /** -1 表示跟随系统亮度；5..100 表示应用内阅读亮度百分比。 */
    val brightnessPercent: Int = -1,
    val showStatusBarInfo: Boolean = true,
) {
    val lineHeightMultiplier: Float
        get() = lineHeightPercent.coerceIn(135, 225) / 100f
}

data class ComicReaderPrefs(
    val mode: ComicReadMode = ComicReadMode.WEBTOON,
    val orientation: ReaderOrientation = ReaderOrientation.AUTO,
    val pageGapDp: Int = 0,
    val background: ComicReaderBackground = ComicReaderBackground.PURE_BLACK,
    val tapTurnPage: Boolean = true,
    val volumeKeyTurn: Boolean = false,
    val keepScreenOn: Boolean = true,
    /** -1 表示跟随系统亮度；5..100 表示应用内阅读亮度百分比。 */
    val brightnessPercent: Int = -1,
    val showPageOverlay: Boolean = true,
)

/**
 * 小说与漫画阅读器偏好持久化（使用整数刻度避免浮点舍入误差）。
 */
class ReaderPreferencesStore(context: Context) {
    private val prefs = context.getSharedPreferences("missu:reader-prefs", Context.MODE_PRIVATE)

    private val _novelPrefs = MutableStateFlow(readNovelPrefs())
    val novelPrefs: StateFlow<NovelReaderPrefs> = _novelPrefs.asStateFlow()

    private val _comicPrefs = MutableStateFlow(readComicPrefs())
    val comicPrefs: StateFlow<ComicReaderPrefs> = _comicPrefs.asStateFlow()

    fun updateNovel(transform: (NovelReaderPrefs) -> NovelReaderPrefs) {
        val next = normalizeNovel(transform(_novelPrefs.value))
        _novelPrefs.value = next
        prefs.edit {
            putString(KEY_NOVEL_THEME, next.theme.name)
            putString(KEY_NOVEL_PAGE_MODE, next.pageMode.name)
            putString(KEY_NOVEL_ORIENTATION, next.orientation.name)
            putBoolean(KEY_NOVEL_TWO_COL_LANDSCAPE, next.twoColumnInLandscape)
            putInt(KEY_NOVEL_FONT_SIZE, next.fontSizeSp)
            putInt(KEY_NOVEL_LINE_HEIGHT, next.lineHeightPercent)
            putInt(KEY_NOVEL_PARAGRAPH_SPACING, next.paragraphSpacingDp)
            putInt(KEY_NOVEL_HORIZONTAL_PADDING, next.horizontalPaddingDp)
            putBoolean(KEY_NOVEL_SERIF, next.serifFont)
            putBoolean(KEY_NOVEL_INDENT, next.firstLineIndent)
            putBoolean(KEY_NOVEL_TAP_TURN, next.tapTurnPage)
            putBoolean(KEY_NOVEL_VOLUME_TURN, next.volumeKeyTurn)
            putBoolean(KEY_NOVEL_KEEP_SCREEN_ON, next.keepScreenOn)
            putInt(KEY_NOVEL_BRIGHTNESS, next.brightnessPercent)
            putBoolean(KEY_NOVEL_STATUS_BAR, next.showStatusBarInfo)
        }
    }

    fun updateComic(transform: (ComicReaderPrefs) -> ComicReaderPrefs) {
        val next = normalizeComic(transform(_comicPrefs.value))
        _comicPrefs.value = next
        prefs.edit {
            putString(KEY_COMIC_MODE, next.mode.name)
            putString(KEY_COMIC_ORIENTATION, next.orientation.name)
            putInt(KEY_COMIC_PAGE_GAP, next.pageGapDp)
            putString(KEY_COMIC_BG, next.background.name)
            putBoolean(KEY_COMIC_TAP_TURN, next.tapTurnPage)
            putBoolean(KEY_COMIC_VOLUME_TURN, next.volumeKeyTurn)
            putBoolean(KEY_COMIC_KEEP_SCREEN_ON, next.keepScreenOn)
            putInt(KEY_COMIC_BRIGHTNESS, next.brightnessPercent)
            putBoolean(KEY_COMIC_PAGE_OVERLAY, next.showPageOverlay)
        }
    }

    private fun readNovelPrefs(): NovelReaderPrefs = normalizeNovel(
        NovelReaderPrefs(
            theme = NovelReaderTheme.fromKey(prefs.getString(KEY_NOVEL_THEME, null)),
            pageMode = NovelPageMode.fromKey(prefs.getString(KEY_NOVEL_PAGE_MODE, null)),
            orientation = ReaderOrientation.fromKey(prefs.getString(KEY_NOVEL_ORIENTATION, null)),
            twoColumnInLandscape = prefs.getBoolean(KEY_NOVEL_TWO_COL_LANDSCAPE, true),
            fontSizeSp = prefs.getInt(KEY_NOVEL_FONT_SIZE, 18),
            lineHeightPercent = prefs.getInt(KEY_NOVEL_LINE_HEIGHT, 175),
            paragraphSpacingDp = prefs.getInt(KEY_NOVEL_PARAGRAPH_SPACING, 16),
            horizontalPaddingDp = prefs.getInt(KEY_NOVEL_HORIZONTAL_PADDING, 22),
            serifFont = prefs.getBoolean(KEY_NOVEL_SERIF, false),
            firstLineIndent = prefs.getBoolean(KEY_NOVEL_INDENT, true),
            tapTurnPage = prefs.getBoolean(KEY_NOVEL_TAP_TURN, true),
            volumeKeyTurn = prefs.getBoolean(KEY_NOVEL_VOLUME_TURN, false),
            keepScreenOn = prefs.getBoolean(KEY_NOVEL_KEEP_SCREEN_ON, false),
            brightnessPercent = prefs.getInt(KEY_NOVEL_BRIGHTNESS, -1),
            showStatusBarInfo = prefs.getBoolean(KEY_NOVEL_STATUS_BAR, true),
        ),
    )

    private fun readComicPrefs(): ComicReaderPrefs = normalizeComic(
        ComicReaderPrefs(
            mode = ComicReadMode.fromKey(prefs.getString(KEY_COMIC_MODE, null)),
            orientation = ReaderOrientation.fromKey(prefs.getString(KEY_COMIC_ORIENTATION, null)),
            pageGapDp = prefs.getInt(KEY_COMIC_PAGE_GAP, 0),
            background = ComicReaderBackground.fromKey(prefs.getString(KEY_COMIC_BG, null)),
            tapTurnPage = prefs.getBoolean(KEY_COMIC_TAP_TURN, true),
            volumeKeyTurn = prefs.getBoolean(KEY_COMIC_VOLUME_TURN, false),
            keepScreenOn = prefs.getBoolean(KEY_COMIC_KEEP_SCREEN_ON, true),
            brightnessPercent = prefs.getInt(KEY_COMIC_BRIGHTNESS, -1),
            showPageOverlay = prefs.getBoolean(KEY_COMIC_PAGE_OVERLAY, true),
        ),
    )

    private fun normalizeNovel(value: NovelReaderPrefs): NovelReaderPrefs = value.copy(
        fontSizeSp = value.fontSizeSp.coerceIn(14, 28),
        lineHeightPercent = ((value.lineHeightPercent.coerceIn(140, 220) / 5f).roundToInt() * 5),
        paragraphSpacingDp = value.paragraphSpacingDp.coerceIn(8, 28),
        horizontalPaddingDp = value.horizontalPaddingDp.coerceIn(14, 34),
        brightnessPercent = if (value.brightnessPercent < 0) -1 else value.brightnessPercent.coerceIn(5, 100),
    )

    private fun normalizeComic(value: ComicReaderPrefs): ComicReaderPrefs = value.copy(
        pageGapDp = if (value.pageGapDp <= 0) 0 else value.pageGapDp.coerceIn(4, 16),
        brightnessPercent = if (value.brightnessPercent < 0) -1 else value.brightnessPercent.coerceIn(5, 100),
    )

    private companion object {
        const val KEY_NOVEL_THEME = "novel.theme"
        const val KEY_NOVEL_PAGE_MODE = "novel.pageMode"
        const val KEY_NOVEL_ORIENTATION = "novel.orientation"
        const val KEY_NOVEL_TWO_COL_LANDSCAPE = "novel.twoColLandscape"
        const val KEY_NOVEL_FONT_SIZE = "novel.fontSize"
        const val KEY_NOVEL_LINE_HEIGHT = "novel.lineHeight"
        const val KEY_NOVEL_PARAGRAPH_SPACING = "novel.paragraphSpacing"
        const val KEY_NOVEL_HORIZONTAL_PADDING = "novel.horizontalPadding"
        const val KEY_NOVEL_SERIF = "novel.serif"
        const val KEY_NOVEL_INDENT = "novel.indent"
        const val KEY_NOVEL_TAP_TURN = "novel.tapTurn"
        const val KEY_NOVEL_VOLUME_TURN = "novel.volumeTurn"
        const val KEY_NOVEL_KEEP_SCREEN_ON = "novel.keepScreenOn"
        const val KEY_NOVEL_BRIGHTNESS = "novel.brightness"
        const val KEY_NOVEL_STATUS_BAR = "novel.statusBar"

        const val KEY_COMIC_MODE = "comic.mode"
        const val KEY_COMIC_ORIENTATION = "comic.orientation"
        const val KEY_COMIC_PAGE_GAP = "comic.pageGap"
        const val KEY_COMIC_BG = "comic.bg"
        const val KEY_COMIC_TAP_TURN = "comic.tapTurn"
        const val KEY_COMIC_VOLUME_TURN = "comic.volumeTurn"
        const val KEY_COMIC_KEEP_SCREEN_ON = "comic.keepScreenOn"
        const val KEY_COMIC_BRIGHTNESS = "comic.brightness"
        const val KEY_COMIC_PAGE_OVERLAY = "comic.pageOverlay"
    }
}
