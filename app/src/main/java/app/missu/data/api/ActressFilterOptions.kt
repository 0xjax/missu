package app.missu.data.api

import app.missu.data.model.FilterOption
import app.missu.data.model.FilterSection
import java.time.Year

/**
 * 女优目录的筛选与排序选项。
 * 参数名 `height / cup / age / debut + sort` 与源站表单及 Go 核心引擎保持一致。
 */
object ActressFilterOptions {

    /** `?sort=` 的两档：站点现行页面只提供这两种排序链接。 */
    const val SORT_VIDEOS = "videos"
    const val SORT_DEBUT = "debut"

    /** 女优月榜（独立路径 `/actresses/ranking`，由 ViewModel 分流到 [MissavApi.getActressRanking]）。 */
    const val SORT_RANKING = "ranking"

    val sorts: List<FilterOption> = listOf(
        FilterOption(SORT_VIDEOS),
        FilterOption(SORT_DEBUT),
        FilterOption(SORT_RANKING),
    )

    private val heights = listOf(
        "131-135", "136-140", "141-145", "146-150", "151-155", "156-160",
        "161-165", "166-170", "171-175", "176-180", "181-185", "186-190",
    ).map { FilterOption(it) }

    private val cups = ('A'..'Q').map { FilterOption(it.toString()) }

    private val ages = listOf(
        "0-20", "20-30", "30-40", "40-50", "50-60", "60-99",
    ).map { FilterOption(it) }

    /** 出道年份：站点语义是「N 年以前」，选项从当前年份倒序到 2000。 */
    private val debutYears: List<FilterOption> = run {
        val current = Year.now().value
        (current downTo 2000).map { FilterOption(it.toString()) }
    }

    val sections: List<FilterSection> = listOf(
        FilterSection("height", heights),
        FilterSection("cup", cups),
        FilterSection("age", ages),
        FilterSection("debut", debutYears),
    )
}
