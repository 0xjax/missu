package app.missu.ui.videos

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import app.missu.R
import app.missu.data.video.VideoFilterGroup
import app.missu.data.video.VideoFilterOption
import app.missu.data.video.VideoSource

/**
 * 将 `:core` 暴露的多源协议键（如 Hanime1 原站繁体参数与固定字段键）映射为当前应用界面语言文案。
 *
 * NOTE: 内容本体（片名、简介、厂牌名、站点原始标签）保留站点直出原文，不做强制繁简改写。
 */
@Composable
internal fun localizedFilterGroupTitle(group: VideoFilterGroup): String = when (group.id) {
    "genre" -> stringResource(R.string.video_filter_genre)
    "sort" -> stringResource(R.string.video_filter_sort)
    "duration" -> stringResource(R.string.video_filter_duration)
    else -> group.title
}

@Composable
internal fun localizedFilterOptionTitle(
    source: VideoSource,
    groupId: String,
    option: VideoFilterOption,
): String {
    if (source != VideoSource.HANIME1) return option.title
    return when (groupId) {
        "genre" -> when (option.id) {
            "全部" -> stringResource(R.string.hanime1_genre_all)
            "裏番" -> stringResource(R.string.hanime1_genre_hentai)
            "泡麵番" -> stringResource(R.string.hanime1_genre_short)
            "2D動畫" -> stringResource(R.string.hanime1_genre_2d)
            "AI生成" -> stringResource(R.string.hanime1_genre_ai)
            "新番預告" -> stringResource(R.string.hanime1_genre_preview)
            else -> option.title
        }

        "sort" -> when (option.id) {
            "最新上市" -> stringResource(R.string.hanime1_sort_latest_release)
            "最新上傳" -> stringResource(R.string.hanime1_sort_latest_upload)
            "本日排行" -> stringResource(R.string.hanime1_sort_daily_rank)
            "本週排行" -> stringResource(R.string.hanime1_sort_weekly_rank)
            "本月排行" -> stringResource(R.string.hanime1_sort_monthly_rank)
            "觀看次數" -> stringResource(R.string.hanime1_sort_views)
            "讚好比例" -> stringResource(R.string.hanime1_sort_likes)
            "時長最長" -> stringResource(R.string.hanime1_sort_longest)
            "他們在看" -> stringResource(R.string.hanime1_sort_watching)
            else -> option.title
        }

        "duration" -> when (option.id) {
            "" -> stringResource(R.string.video_duration_all)
            "1 分鐘 +" -> stringResource(R.string.video_duration_min_plus, 1)
            "5 分鐘 +" -> stringResource(R.string.video_duration_min_plus, 5)
            "10 分鐘 +" -> stringResource(R.string.video_duration_min_plus, 10)
            "20 分鐘 +" -> stringResource(R.string.video_duration_min_plus, 20)
            "30 分鐘 +" -> stringResource(R.string.video_duration_min_plus, 30)
            "60 分鐘 +" -> stringResource(R.string.video_duration_min_plus, 60)
            "0 - 10 分鐘" -> stringResource(R.string.video_duration_range, 10)
            "0 - 20 分鐘" -> stringResource(R.string.video_duration_range, 20)
            else -> option.title
        }

        else -> option.title
    }
}

@Composable
internal fun localizedMetadataLabel(label: String): String = when (label) {
    "publisher" -> stringResource(R.string.video_meta_publisher)
    "quality", "画质" -> stringResource(R.string.video_meta_quality)
    "release_date" -> stringResource(R.string.video_meta_release_date)
    "views" -> stringResource(R.string.video_meta_views)
    "source", "来源" -> stringResource(R.string.video_meta_source)
    else -> label
}
