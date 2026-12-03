package app.missu.data.api

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Rect
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Response
import okhttp3.ResponseBody.Companion.asResponseBody
import okio.Buffer
import org.json.JSONObject
import java.io.IOException

class AsuraImageInterceptor : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val response = chain.proceed(chain.request())
        val fragment = chain.request().url.fragment ?: return response
        if (!fragment.startsWith("{")) return response
        val data = runCatching { JSONObject(fragment) }.getOrNull() ?: return response
        val tileData = data.optJSONArray("tiles") ?: return response
        val columns = data.optInt("tile_cols")
        val rows = data.optInt("tile_rows")
        if (columns <= 0 || rows <= 0 || tileData.length() != columns * rows) return response
        val tiles = IntArray(tileData.length()) { tileData.optInt(it, -1) }
        if (tiles.any { it !in 0 until columns * rows }) return response

        val source = response.use { BitmapFactory.decodeStream(it.body.byteStream()) }
            ?: throw IOException("Failed to decode Asura image")
        val tileWidth = source.width / columns
        val tileHeight = source.height / rows
        val output = Bitmap.createBitmap(tileWidth * columns, tileHeight * rows, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(output)
        for (index in tiles.indices) {
            val destination = tiles[index]
            val sourceColumn = index % columns
            val sourceRow = index / columns
            val destinationColumn = destination % columns
            val destinationRow = destination / columns
            val sourceRect = Rect(
                sourceColumn * tileWidth,
                sourceRow * tileHeight,
                (sourceColumn + 1) * tileWidth,
                (sourceRow + 1) * tileHeight,
            )
            val destinationRect = Rect(
                destinationColumn * tileWidth,
                destinationRow * tileHeight,
                (destinationColumn + 1) * tileWidth,
                (destinationRow + 1) * tileHeight,
            )
            canvas.drawBitmap(source, sourceRect, destinationRect, null)
        }
        val buffer = Buffer().apply {
            output.compress(Bitmap.CompressFormat.WEBP, 100, outputStream())
        }
        source.recycle()
        output.recycle()
        return response.newBuilder()
            .body(buffer.asResponseBody("image/webp".toMediaType()))
            .build()
    }
}
