package app.missu.data.comic

import java.util.Base64
import kotlin.math.abs

internal data class ComixMaterial(
    val bytes: ByteArray,
    val keyId: String,
)

internal object ComixMaterialParser {
    fun parse(source: String): ComixMaterial {
        val decoder = createDecoder(source)
        val materialStart = source.indexOf(MATERIAL_INIT).takeIf { it >= 0 }
            ?: error("Missing Comix material size")
        val chunks = CHUNKS.findAll(source.substring(0, materialStart)).lastOrNull()
            ?: error("Missing Comix chunks")
        val block = source.substring(chunks.range.last + 1, materialStart)
        val valueTable = VALUE_TABLE.find(block)?.groupValues?.get(1)
            ?: error("Missing Comix value table")
        val values = parseValues(source, decoder, valueTable)
        val definitions = parseDefinitions(source, decoder, chunks.groupValues[2])
        val material = ByteArray(MATERIAL_SIZE)
        definitions.forEach { definition ->
            val id = definition.getValue("id")
            val start = definition.getValue("start").toInt()
            val mask = definition.getValue("mask").toInt()
            val enc = definition.getValue("enc").toInt()
            val sourceValue = values.getValue(id)
            val decoded = when (enc) {
                1 -> (sourceValue as String).map { it.code - 33 }
                2 -> when (sourceValue) {
                    is List<*> -> (sourceValue as List<*>).drop(1).map { it as Int }
                    else -> (sourceValue as String).drop(1).map { it.code }
                }
                else -> when (sourceValue) {
                    is List<*> -> sourceValue as List<Int>
                    else -> (sourceValue as String).map { it.code }
                }
            }
            decoded.forEachIndexed { index, value ->
                material[start + index] = (value xor mask).toByte()
            }
        }
        val keyIdMatch = KEY_ID.find(block) ?: error("Missing Comix key id")
        require(decoder(keyIdMatch.groupValues[1].toInt()) == "kid")
        return ComixMaterial(material, decoder(keyIdMatch.groupValues[2].toInt()))
    }

    private fun createDecoder(source: String): (Int) -> String {
        val prelude = PRELUDE.find(source) ?: error("Missing Comix decoder prelude")
        val decoderName = prelude.groupValues[1]
        val tableName = prelude.groupValues[2]
        val arrayPattern = Regex("function $tableName\\(\\)\\{const \\w+=\\[")
        val arrayStart = (arrayPattern.find(source) ?: error("Missing Comix string table")).range.last
        val arrayText = balanced(source, arrayStart, '[', ']')
        val words = arrayText.toJsonElement().array()?.mapNotNull { it.text() }.orEmpty()
        require(words.isNotEmpty()) { "Missing Comix string table" }
        val prefix = source.substringBefore("import{")
        val rotation = ROTATION.find(prefix) ?: error("Missing Comix rotation")
        val target = rotation.groupValues[1].toDouble()
        val expression = rotation.groupValues[2]
        val offsetPattern = Regex("function $decoderName\\([^)]*\\)\\{[^}]*?-=(\\d+)")
        val offset = (offsetPattern.find(source) ?: error("Missing Comix decoder offset")).groupValues[1].toInt()
        repeat(words.size) { shift ->
            val shifted = words.drop(shift) + words.take(shift)
            val decode = { index: Int ->
                shifted.getOrNull(index - offset)?.let(::decodeString).orEmpty()
            }
            if (runCatching { abs(Expression(expression, decode).evaluate() - target) < 0.000001 }.getOrDefault(false)) return decode
        }
        error("Unable to align Comix string table")
    }

    private fun parseValues(source: String, decode: (Int) -> String, valueTable: String): Map<String, Any> {
        val values = mutableMapOf<String, Any>()
        val assignment = Regex("$valueTable\\[\\w+\\((\\d+)\\)]=(?:\\[([^]]*)]|\\w+\\((\\d+)\\))")
        assignment.findAll(source).forEach { match ->
            val id = decode(match.groupValues[1].toInt())
            values[id] = match.groupValues[2].takeIf { it.isNotEmpty() }
                ?.split(',')?.map { it.trim().toInt() }
                ?: decode(match.groupValues[3].toInt())
        }
        return values
    }

    private fun parseDefinitions(source: String, decode: (Int) -> String, chunkNames: String): List<Map<String, String>> {
        val definitions = mutableMapOf<String, MutableMap<String, String>>()
        PROPERTY_ASSIGNMENT.findAll(source).forEach { match ->
            val variable = match.groupValues[1]
            val property = decode(match.groupValues[2].toInt())
            definitions.getOrPut(variable) { mutableMapOf() }[property] = match.groupValues[3]
        }
        ID_ASSIGNMENT.findAll(source).forEach { match ->
            val variable = match.groupValues[1]
            definitions.getOrPut(variable) { mutableMapOf() }["id"] = decode(match.groupValues[2].toInt())
        }
        val names = chunkNames.split(',').map { it.trim() }
        return names.map { definitions.getValue(it) }
    }

    private fun balanced(source: String, start: Int, open: Char, close: Char): String {
        var depth = 0
        var quoted = false
        var escaped = false
        for (index in start until source.length) {
            val char = source[index]
            if (quoted) {
                if (char == '"' && !escaped) quoted = false
                escaped = char == '\\' && !escaped
                if (char != '\\') escaped = false
                continue
            }
            when (char) {
                '"' -> quoted = true
                open -> depth += 1
                close -> {
                    depth -= 1
                    if (depth == 0) return source.substring(start, index + 1)
                }
            }
        }
        error("Unclosed Comix data block")
    }

    private fun jsNumber(value: String): Double {
        val number = LEADING_NUMBER.find(value.trimStart())?.value ?: return Double.NaN
        return number.toDouble()
    }

    private fun decodeString(value: String): String {
        val normalized = value.map { char ->
            val index = CUSTOM_ALPHABET.indexOf(char)
            if (index >= 0) STANDARD_ALPHABET[index] else char
        }.joinToString("")
        return String(Base64.getDecoder().decode(normalized), Charsets.UTF_8)
    }

    private class Expression(
        private val text: String,
        private val decode: (Int) -> String,
    ) {
        private var index = 0

        fun evaluate(): Double {
            val result = additive()
            require(index == text.length) { "Unexpected Comix expression at $index" }
            return result
        }

        private fun additive(): Double {
            var value = multiplicative()
            while (true) {
                when {
                    consume('+') -> value += multiplicative()
                    consume('-') -> value -= multiplicative()
                    else -> return value
                }
            }
        }

        private fun multiplicative(): Double {
            var value = unary()
            while (true) {
                when {
                    consume('*') -> value *= unary()
                    consume('/') -> value /= unary()
                    else -> return value
                }
            }
        }

        private fun unary(): Double = when {
            consume('+') -> unary()
            consume('-') -> -unary()
            else -> primary()
        }

        private fun primary(): Double {
            if (consume('(')) {
                val value = additive()
                require(consume(')'))
                return value
            }
            if (text[index].isDigit()) {
                val start = index
                while (index < text.length && text[index].isDigit()) index += 1
                return text.substring(start, index).toDouble()
            }
            val start = index
            while (index < text.length && (text[index].isLetterOrDigit() || text[index] == '_')) index += 1
            val name = text.substring(start, index)
            require(name.isNotEmpty() && consume('('))
            return when (name) {
                "parseInt" -> {
                    val value = primary()
                    require(consume(')'))
                    value
                }
                else -> {
                    val numberStart = index
                    while (index < text.length && text[index].isDigit()) index += 1
                    val decoded = decode(text.substring(numberStart, index).toInt())
                    require(consume(')'))
                    jsNumber(decoded)
                }
            }
        }

        private fun consume(expected: Char): Boolean {
            if (index >= text.length || text[index] != expected) return false
            index += 1
            return true
        }
    }

    private const val MATERIAL_SIZE = 1088
    private const val MATERIAL_INIT = "new Uint8Array(1088)"
    private const val CUSTOM_ALPHABET = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+/="
    private const val STANDARD_ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="
    private val PRELUDE = Regex("^const \\w+=(\\w+);!function\\(\\)\\{const \\w+=\\w+,\\w+=(\\w+)\\(\\);")
    private val ROTATION = Regex("if\\((\\d+)===([\\s\\S]*)\\)break")
    private val PROPERTY_ASSIGNMENT = Regex("(\\w+)\\[\\w+\\((\\d+)\\)]=(\\d+)")
    private val ID_ASSIGNMENT = Regex("(\\w+)\\.id=\\w+\\((\\d+)\\)")
    private val CHUNKS = Regex("var (\\w+)=\\[(\\w+(?:,\\w+)+)]")
    private val VALUE_TABLE = Regex("function \\w+\\([^)]*\\)\\{const \\w+=\\w+,\\w+=(\\w+)\\[\\w+]")
    private val KEY_ID = Regex("const \\w+=\\{\\};\\w+\\[\\w+\\((\\d+)\\)]=\\w+\\((\\d+)\\)")
    private val LEADING_NUMBER = Regex("[+-]?\\d+")
}
