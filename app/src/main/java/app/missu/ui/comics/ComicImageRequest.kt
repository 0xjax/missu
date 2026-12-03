package app.missu.ui.comics

import app.missu.data.api.SourceConfig
import app.missu.data.comic.ComicImage
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

internal fun ImageRequest.Builder.comicImage(image: ComicImage?): ImageRequest.Builder =
    data(image?.url).httpHeaders(
        NetworkHeaders.Builder()
            .set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
            .apply { image?.referer?.let { set("Referer", it) } }
            .build(),
    )
