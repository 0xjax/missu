package app.missu.data.model

/** 一个筛选选项：`value` 直接进 query。 */
data class FilterOption(val value: String)

/** 一组筛选：`key` 同时是 query 参数名，也是界面取文案的键。 */
data class FilterSection(val key: String, val options: List<FilterOption>)
