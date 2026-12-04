package app.missu.data.novel

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonPrimitive

internal val novelJson = Json { ignoreUnknownKeys = true }

internal fun String.toNovelJson(): JsonElement = novelJson.parseToJsonElement(this)

internal fun JsonElement?.novelObject(): JsonObject? = this as? JsonObject

internal fun JsonElement?.novelArray(): JsonArray? = this as? JsonArray

internal fun JsonElement?.novelText(): String? = runCatching {
    this?.jsonPrimitive?.contentOrNull
}.getOrNull()

internal fun JsonElement?.novelInt(): Int? = runCatching {
    this?.jsonPrimitive?.intOrNull
}.getOrNull() ?: novelText()?.toIntOrNull()

internal fun JsonElement?.novelBoolean(): Boolean? = runCatching {
    this?.jsonPrimitive?.booleanOrNull
}.getOrNull()
