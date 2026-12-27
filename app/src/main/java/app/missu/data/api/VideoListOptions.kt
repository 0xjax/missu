package app.missu.data.api

/**
 * 视频列表的两个口径：排序与过滤。
 *
 * 只放**值**，界面文案在 UI 侧按 key 组合（同 [ActressFilterOptions]）。
 */
object VideoListOptions {

    /** 7 种排序。`null` 表示不传、用站点默认序。 */
    enum class Sort(val value: String) {
        RELEASED_AT("released_at"),
        PUBLISHED_AT("published_at"),
        SAVED("saved"),
        TODAY_VIEWS("today_views"),
        WEEKLY_VIEWS("weekly_views"),
        MONTHLY_VIEWS("monthly_views"),
        VIEWS("views"),
        ;

        companion object {
            fun fromKey(key: String?): Sort? = entries.firstOrNull { it.name == key }

            fun fromValue(value: String?): Sort? = entries.firstOrNull { it.value == value }
        }
    }

    /**
     * 3 种过滤，互斥。`null` 表示不过滤（「全部」）。
     * NOTE: 顺序就是界面上的顺序——中文字幕放最前。
     */
    enum class Filter(val value: String) {
        CHINESE_SUBTITLE("chinese-subtitle"),
        INDIVIDUAL("individual"),
        MULTIPLE("multiple"),
        ;

        companion object {
            fun fromKey(key: String?): Filter? = entries.firstOrNull { it.name == key }

            fun fromValue(value: String?): Filter? = entries.firstOrNull { it.value == value }
        }
    }
}

/** 拼一个视频列表页的请求路径：`path?sort=…&filters=…&page=N`。 */
fun videoListPath(
    path: String,
    page: Int = 1,
    sort: VideoListOptions.Sort? = null,
    filter: VideoListOptions.Filter? = null,
): String {
    val params = buildList {
        if (sort != null) add("sort=${sort.value}")
        if (filter != null) add("filters=${filter.value}")
        if (page > 1) add("page=$page")
    }
    if (params.isEmpty()) return path
    val separator = if (path.contains('?')) '&' else '?'
    return path + separator + params.joinToString("&")
}

private val ENTITY_LIST_KINDS = setOf("actresses", "genres", "makers")

/**
 * 「站点默认排序」的缓存组：同一类的列表共用一个学习结果。
 * 归一化走 [SourceConfig.contentPath]（剥掉 `/dmNNN` 与语言段）。
 */
fun videoListSortGroup(path: String): String {
    val normalized = SourceConfig.contentPath(path.substringBefore('?'))
    val segments = normalized.split('/').filter { it.isNotEmpty() }
    return if (segments.size == 2 && segments[0] in ENTITY_LIST_KINDS) "/${segments[0]}/…" else normalized
}
