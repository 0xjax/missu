package app.missu.ui.novels

import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.Constraints
import kotlin.math.ceil

internal data class NovelPageBlock(
    val paragraphIndex: Int,
    val text: String,
    /** 是否为原段落末尾片段（仅段尾块附加段间距，避免跨页段落中间多出空隙）。 */
    val isParagraphEnd: Boolean,
)

internal data class NovelColumnPage(
    val hasHeader: Boolean,
    val blocks: List<NovelPageBlock>,
    val firstParagraphIndex: Int,
)

/**
 * 一个物理屏幕展示的书页单元：竖屏或单栏时只有 [left]，横屏双栏时左右两栏同时呈现。
 */
internal data class NovelSpread(
    val left: NovelColumnPage,
    val right: NovelColumnPage? = null,
) {
    val firstParagraphIndex: Int
        get() = left.firstParagraphIndex

    fun containsParagraph(paragraphIndex: Int): Boolean {
        if (left.blocks.any { it.paragraphIndex == paragraphIndex }) return true
        if (right?.blocks?.any { it.paragraphIndex == paragraphIndex } == true) return true
        return false
    }
}

/**
 * 基于 Compose [TextMeasurer] 的精确像素级小说分页器：
 * 按真实渲染行高切分段落，绝不截断半行文字，支持横屏自动合成双栏书页。
 */
internal fun paginateNovelChapter(
    chapterTitle: String,
    paragraphs: List<String>,
    columnWidthPx: Int,
    columnHeightPx: Int,
    textMeasurer: TextMeasurer,
    titleStyle: TextStyle,
    bodyStyle: TextStyle,
    headerExtraHeightPx: Int,
    paragraphSpacingPx: Int,
    twoColumn: Boolean,
): List<NovelSpread> {
    if (columnWidthPx <= 40 || columnHeightPx <= 80) {
        val fallback = NovelColumnPage(
            hasHeader = true,
            blocks = paragraphs.mapIndexed { idx, text -> NovelPageBlock(idx, text, isParagraphEnd = true) },
            firstParagraphIndex = 0,
        )
        return listOf(NovelSpread(fallback))
    }

    val pages = mutableListOf<NovelColumnPage>()
    val constraints = Constraints(maxWidth = columnWidthPx)

    var currentHasHeader = true
    var currentBlocks = mutableListOf<NovelPageBlock>()
    var usedHeight = 0

    // 第 1 栏顶部预留章节标题高度。
    val titleLayout = textMeasurer.measure(
        text = chapterTitle,
        style = titleStyle,
        constraints = constraints,
    )
    usedHeight = (titleLayout.size.height + headerExtraHeightPx).coerceAtMost(columnHeightPx)

    fun flushPage() {
        val firstPara = currentBlocks.firstOrNull()?.paragraphIndex ?: 0
        pages += NovelColumnPage(
            hasHeader = currentHasHeader,
            blocks = currentBlocks.toList(),
            firstParagraphIndex = firstPara,
        )
        currentHasHeader = false
        currentBlocks = mutableListOf()
        usedHeight = 0
    }

    paragraphs.forEachIndexed { paragraphIndex, paragraph ->
        if (paragraph.isEmpty()) return@forEachIndexed
        val layout = textMeasurer.measure(
            text = paragraph,
            style = bodyStyle,
            constraints = constraints,
        )
        val lineCount = layout.lineCount
        if (lineCount <= 0) return@forEachIndexed

        var sliceStartLine = 0
        while (sliceStartLine < lineCount) {
            var sliceEndLine = sliceStartLine
            var sliceHeight = 0
            while (sliceEndLine < lineCount) {
                val lineHeight = ceil(
                    (layout.getLineBottom(sliceEndLine) - layout.getLineTop(sliceEndLine)).toDouble(),
                ).toInt().coerceAtLeast(1)
                if (usedHeight + sliceHeight + lineHeight <= columnHeightPx) {
                    sliceHeight += lineHeight
                    sliceEndLine += 1
                } else {
                    break
                }
            }

            if (sliceEndLine == sliceStartLine) {
                // 当前栏放不下一行：若本栏已有内容则换新栏；若空栏仍放不下则强制放一行防死循环。
                if (currentBlocks.isNotEmpty() || currentHasHeader) {
                    flushPage()
                    continue
                } else {
                    sliceEndLine = sliceStartLine + 1
                    sliceHeight = ceil(
                        (layout.getLineBottom(sliceStartLine) - layout.getLineTop(sliceStartLine)).toDouble(),
                    ).toInt().coerceAtLeast(1)
                }
            }

            val startChar = layout.getLineStart(sliceStartLine).coerceIn(0, paragraph.length)
            val endChar = layout.getLineEnd(sliceEndLine - 1, visibleEnd = true).coerceIn(startChar, paragraph.length)
            val piece = paragraph.substring(startChar, endChar)
            val isEnd = sliceEndLine >= lineCount
            if (piece.isNotEmpty()) {
                currentBlocks += NovelPageBlock(
                    paragraphIndex = paragraphIndex,
                    text = piece,
                    isParagraphEnd = isEnd,
                )
            }
            usedHeight += sliceHeight
            if (isEnd) {
                usedHeight += paragraphSpacingPx
            }
            sliceStartLine = sliceEndLine
            if (!isEnd) {
                flushPage()
            }
        }
    }

    if (currentBlocks.isNotEmpty() || pages.isEmpty()) {
        flushPage()
    }

    if (!twoColumn) {
        return pages.map { NovelSpread(left = it, right = null) }
    }

    val spreads = mutableListOf<NovelSpread>()
    var i = 0
    while (i < pages.size) {
        val left = pages[i]
        val right = pages.getOrNull(i + 1)
        spreads += NovelSpread(left = left, right = right)
        i += 2
    }
    return spreads
}

internal fun findSpreadIndexForParagraph(
    spreads: List<NovelSpread>,
    paragraphIndex: Int,
    startAtEnd: Boolean,
): Int {
    if (spreads.isEmpty()) return 0
    if (startAtEnd) return spreads.lastIndex
    if (paragraphIndex <= 0) return 0
    val exact = spreads.indexOfFirst { it.containsParagraph(paragraphIndex) }
    if (exact >= 0) return exact
    val nearest = spreads.indexOfLast { it.firstParagraphIndex <= paragraphIndex }
    return nearest.coerceIn(0, spreads.lastIndex)
}
