package app.missu.data.comic

import java.util.Base64
import kotlin.math.abs

internal data class ComixMaterial(
    val bytes: ByteArray,
    val keyId: String,
)

internal object ComixMaterialParser {
    fun parse(source: String): ComixMaterial =
        if (source.contains(MATERIAL_INIT)) parseLegacy(source) else parseSecure(source)

    private fun parseLegacy(source: String): ComixMaterial {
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
        val (material, _) = assembleMaterial(definitions, values)
        val keyIdMatch = KEY_ID.find(block) ?: error("Missing Comix key id")
        require(decoder(keyIdMatch.groupValues[1].toInt()) == "kid")
        return ComixMaterial(material, decoder(keyIdMatch.groupValues[2].toInt()))
    }

    /**
     * NOTE: 从 2026-12 起 comix.li 将材料构造迁移至 VM 混淆模块 `secure-*.js`。
     * 本方法在纯 JVM 环境下静态解码目标字节码函数（不执行 JS、不依赖浏览器引擎），
     * 所有随机变量名、opcode/tag 编号、header 位掩码及指令读取顺序均从当前脚本当场提取。
     */
    private fun parseSecure(source: String): ComixMaterial {
        val fMatch = SECURE_EXPORT.find(source) ?: error("Missing Comix secure export")
        val kid = fMatch.groupValues[1].ifEmpty { fMatch.groupValues[4] }
        val eFn = fMatch.groupValues[2].ifEmpty { fMatch.groupValues[3] }
        val fPos = fMatch.range.first

        val eHeader = Regex(
            "(?:function\\s+${Regex.escape(eFn)}\\s*\\(\\s*\\)|" +
                "(?:var|let|const|,)\\s*${Regex.escape(eFn)}\\s*=\\s*function\\s*\\(\\s*\\))\\s*\\{",
        ).find(source) ?: error("Missing Comix material function")
        val (eBody, _) = balancedBlock(source, eHeader.range.last, '{', '}')
        val excluded = setOf(eFn, "void", "this", "arguments", "Object", "true", "false", "null", "undefined")
        val captured = linkedSetOf<String>().apply {
            CAPTURE_VALUE.findAll(eBody).forEach { add(it.groupValues[1]) }
            CAPTURE_RETURN.findAll(eBody).forEach { add(it.groupValues[1]) }
            CAPTURE_ARRAY.findAll(eBody).forEach { m ->
                m.groupValues[1].split(',').forEach { token -> add(token.trim()) }
            }
            removeAll(excluded)
        }
        require(captured.isNotEmpty()) { "Missing Comix material captures" }

        val intConstants = parseSecureIntConstants(source)
        val eCall = extractVmCall(eBody) ?: error("Missing Comix vm entry call")
        val (vmFn, eArgs) = eCall

        var cVar: String? = null
        var cArgs: List<String>? = null
        val aCandidates = linkedSetOf<String>()
        for (cand in captured) {
            val cHeader = Regex("function\\s+${Regex.escape(cand)}\\s*\\([^)]*\\)\\s*\\{").find(source)
                ?: continue
            val (cBody, _) = balancedBlock(source, cHeader.range.last, '{', '}')
            val arrayCaptures = CAPTURE_ARRAY.findAll(cBody)
                .flatMap { m -> m.groupValues[1].split(',').asSequence().map(String::trim) }
                .filter { it.isNotEmpty() && it !in excluded }
                .toList()
            val cCall = extractVmCall(cBody)
            if (arrayCaptures.isNotEmpty() && cCall?.first == vmFn) {
                cVar = cand
                cArgs = cCall.second
                aCandidates.addAll(arrayCaptures)
            }
        }
        aCandidates.addAll(captured)
        val aValues = parseSecureChunkValues(source, fPos, aCandidates)
        val funcIdxSlots = if (cArgs != null && cArgs.size == eArgs.size) {
            eArgs.indices.filter { idx ->
                val ev = eArgs[idx].toIntOrNull()
                val cv = cArgs[idx].toIntOrNull()
                ev != null && cv != null && ev != cv
            }
        } else {
            emptyList()
        }
        val bFuncIndices = linkedSetOf<Int>()
        for (cand in captured) {
            if (cand == cVar) continue
            val callMatch = Regex(
                "(?:var |let |const |,)\\s*${Regex.escape(cand)}\\s*=\\s*\\(\\(\\)=>\\s*${Regex.escape(vmFn)}\\(",
            ).find(source) ?: continue
            val (argsBlock, _) = balancedBlock(source, callMatch.range.last, '(', ')')
            val bArgs = splitTopLevelArgs(argsBlock.substring(1, argsBlock.length - 1))
            if (funcIdxSlots.isNotEmpty()) {
                funcIdxSlots.forEach { slot ->
                    bArgs.getOrNull(slot)?.toIntOrNull()?.let { bFuncIndices.add(it) }
                }
            } else {
                bArgs.forEachIndexed { idx, arg ->
                    val v = arg.toIntOrNull()
                    if (v != null && bArgs.getOrNull(idx) != eArgs.getOrNull(idx)) {
                        bFuncIndices.add(v)
                    }
                }
            }
        }
        require(bFuncIndices.isNotEmpty()) { "Missing Comix chunk definition bytecode index" }

        val decodeVmm = createSecureStringDecoder(source)
        val mc = parseSecureBytecodeTable(source, decodeVmm)
        val mnMatch = SECURE_MN_INIT.find(source) ?: error("Missing Comix vm key reference")
        val mnIndex = mnMatch.groupValues[3].toInt()
        val dtDecode = createSecureBase64Decoder(source)
        val xorKey = computeSecureXorKey(source, dtDecode, mc[mnIndex])

        val readerSpec = parseSecureReaderSpec(source)
        val doTags = parseSecureDoTags(source, readerSpec, intConstants)
        val dkLayout = parseSecureDkLayout(source, readerSpec, intConstants)

        for (funcIdx in bFuncIndices) {
            if (funcIdx !in mc.indices) continue
            val raw = dtDecode(mc[funcIdx])
            for (i in raw.indices) {
                raw[i] = (raw[i].toInt() xor xorKey[i % xorKey.length].code).toByte()
            }
            val parsed = decodeBytecodeDefinitions(raw, readerSpec, doTags, dkLayout) ?: continue
            val (pool, args, keyCandidates) = parsed
            if (!pool.containsAll(REQUIRED_DEFINITION_KEYS)) continue

            for (keyXor in keyCandidates) {
                val definitions = extractChunkDefinitions(args, pool, keyXor)
                if (definitions.isEmpty()) continue
                val (material, fullCoverage) = assembleMaterial(definitions, aValues)
                if (fullCoverage) return ComixMaterial(material, kid)
            }
        }
        error("Unable to parse Comix secure material")
    }

    private fun parseSecureChunkValues(
        source: String,
        fPos: Int,
        candidates: Set<String>,
    ): Map<String, Any> {
        val prefix = source.substring(0, fPos)
        for (aCand in candidates) {
            val escaped = Regex.escape(aCand)
            val declPattern = Regex("(?:var |let |const |,)$escaped=")
            val assignAt = Regex("$escaped(?:\\.($JS_ID)|\\[[\"']($JS_ID)[\"']])=")
            val firstAssignPattern = Regex("(?:;|,)\\s*$escaped(?:\\.$JS_ID|\\[[\"']$JS_ID[\"']])=")
            for (decl in declPattern.findAll(prefix)) {
                val windowEnd = minOf(fPos, decl.range.last + 600)
                val firstAssign = firstAssignPattern.find(source.substring(0, windowEnd), decl.range.last + 1)
                    ?: continue
                val values = mutableMapOf<String, Any>()
                var pos = firstAssign.range.first
                while (pos < fPos) {
                    while (pos < fPos && (source[pos] == ';' || source[pos] == ',' || source[pos].isWhitespace())) {
                        pos += 1
                    }
                    val assign = assignAt.matchAt(source, pos) ?: break
                    val key = assign.groupValues[1].ifEmpty { assign.groupValues[2] }
                    var valPos = assign.range.last + 1
                    while (valPos < fPos && source[valPos].isWhitespace()) valPos += 1
                    if (valPos >= fPos) break
                    pos = when (source[valPos]) {
                        '[' -> {
                            val (arrText, nextPos) = balancedBlock(source, valPos, '[', ']')
                            val ints = arrText.substring(1, arrText.length - 1).split(',')
                                .mapNotNull { it.trim().takeIf(String::isNotEmpty)?.toInt() }
                            values[key] = ints
                            nextPos
                        }
                        '"', '\'' -> {
                            val (text, nextPos) = readJsString(source, valPos)
                            values[key] = text
                            nextPos
                        }
                        else -> break
                    }
                }
                if (values.isNotEmpty()) return values
            }
        }
        error("Missing Comix chunk values")
    }

    private fun createSecureStringDecoder(source: String): (Int) -> String {
        val getter = SECURE_VMM_GETTER.find(source) ?: error("Missing Comix secure string getter")
        val offset = getter.groupValues[3].toInt()
        val tableFn = getter.groupValues[4]
        val arrMatch = Regex("function\\s+${Regex.escape(tableFn)}\\s*\\(\\)\\s*\\{(?:var|let|const)\\s+$JS_ID=\\[")
            .find(source) ?: error("Missing Comix secure string table")
        val (arrayText, arrEnd) = balancedBlock(source, arrMatch.range.last, '[', ']')
        val words = parseJsStringArray(arrayText)
        require(words.isNotEmpty()) { "Missing Comix secure string table" }
        val breakPos = source.indexOf(")break", arrEnd).takeIf { it >= 0 }
            ?: error("Missing Comix secure rotation")
        val ifPos = source.lastIndexOf("if(", breakPos).takeIf { it >= arrEnd }
            ?: error("Missing Comix secure rotation")
        val eqPos = source.indexOf("===", ifPos).takeIf { it in ifPos until breakPos }
            ?: error("Missing Comix secure rotation")
        val target = source.substring(ifPos + 3, eqPos).toDouble()
        val expression = source.substring(eqPos + 3, breakPos)
        return alignStringRotation(words, offset, target, expression, rawStrings = true, anchorLeading = true)
    }

    private fun parseJsStringArray(arrayText: String): List<String> {
        val result = mutableListOf<String>()
        var index = 1
        val end = arrayText.length - 1
        while (index < end) {
            while (index < end && (arrayText[index] == ',' || arrayText[index].isWhitespace())) index += 1
            if (index >= end) break
            if (arrayText[index] == '"' || arrayText[index] == '\'') {
                val (str, next) = readJsString(arrayText, index)
                result.add(str)
                index = next
            } else {
                index += 1
            }
        }
        return result
    }

    private fun parseSecureBytecodeTable(source: String, decodeVmm: (Int) -> String): List<String> {
        val mnMatch = SECURE_MN_INIT.find(source) ?: error("Missing Comix bytecode table ref")
        val mcName = mnMatch.groupValues[2]
        val mcArr = Regex("(?:(?:var|let|const)\\s+|,)${Regex.escape(mcName)}\\s*=\\s*\\[")
            .find(source) ?: error("Missing Comix bytecode table")
        val (mcText, _) = balancedBlock(source, mcArr.range.last, '[', ']')
        val items = mutableListOf<String>()
        var index = 1
        val end = mcText.length - 1
        while (index < end) {
            while (index < end && (mcText[index] == ',' || mcText[index].isWhitespace())) index += 1
            if (index >= end) break
            if (mcText[index] == '"' || mcText[index] == '\'') {
                val (str, next) = readJsString(mcText, index)
                items.add(str)
                index = next
            } else {
                val closeParen = mcText.indexOf(')', index).takeIf { it in index until end }
                    ?: error("Malformed Comix bytecode entry")
                val call = mcText.substring(index, closeParen + 1)
                val arg = CALL_ARG_INT.find(call)?.groupValues?.get(1)?.toInt()
                    ?: error("Missing Comix bytecode table index")
                items.add(decodeVmm(arg))
                index = closeParen + 1
            }
        }
        return items
    }

    private fun createSecureBase64Decoder(source: String): (String) -> ByteArray {
        val alphabet = SECURE_CUSTOM_B64.find(source)?.groupValues?.get(1)
            ?: error("Missing Comix custom base64 alphabet")
        val rev = IntArray(128) { -1 }
        for (i in alphabet.indices) {
            val code = alphabet[i].code
            if (code < 128) rev[code] = i
        }
        return { str ->
            val pad = when {
                str.endsWith("==") -> 2
                str.endsWith("=") -> 1
                else -> 0
            }
            val len = ((3 * str.length) ushr 2) - pad
            val out = ByteArray(len)
            var outIdx = 0
            var i = 0
            while (i < str.length) {
                val a = rev[str[i].code]
                val b = rev[str[i + 1].code]
                val c = rev[str[i + 2].code]
                val d = rev[str[i + 3].code]
                out[outIdx++] = ((a shl 2) or (b ushr 4)).toByte()
                if (outIdx < len) out[outIdx++] = (((b and 15) shl 4) or (c ushr 2)).toByte()
                if (outIdx < len) out[outIdx++] = (((c and 3) shl 6) or d).toByte()
                i += 4
            }
            out
        }
    }

    private fun computeSecureXorKey(
        source: String,
        dtDecode: (String) -> ByteArray,
        mnEncoded: String,
    ): String {
        val dfMatch = SECURE_DF.find(source) ?: error("Missing Comix seed helper")
        val dfName = dfMatch.groupValues[1]
        var dc = dfMatch.groupValues[3].toLong().toInt()
        val c1 = dfMatch.groupValues[5].toLong().toInt()
        val sh1 = dfMatch.groupValues[6].toInt()
        val sh2 = dfMatch.groupValues[7].toInt()
        val c2 = dfMatch.groupValues[8].ifEmpty { dfMatch.groupValues[9] }.toLong().toInt()
        val sh3 = dfMatch.groupValues[10].toInt()
        dc = (dc xor (dc ushr sh1)) * c1
        dc = (dc xor (dc ushr sh2)) * c2
        dc = dc xor (dc ushr sh3)
        val dy = dc.toUInt().toString(16).padStart(8, '0')

        // NOTE: 混淆器会随机重排函数声明顺序，navigator 探测片段不一定紧邻 seed 函数，优先按 seed 调用点定位再回落全文件。
        val dfHexCall = Regex("(?:\"00000000\"|'00000000')\\+${Regex.escape(dfName)}\\(\\)\\.toString\\(16\\)\\)\\.slice\\(-8\\)")
        val navProp = dfHexCall.findAll(source).firstNotNullOfOrNull { call ->
            val tail = source.substring(call.range.last + 1, minOf(source.length, call.range.last + 500))
            SECURE_NAV_PROP.find(tail)?.groupValues?.get(1)
        } ?: SECURE_NAV_PROP.find(source)?.groupValues?.get(1)
        val da = when (navProp) {
            "appCodeName" -> "Mozilla"
            "product" -> "Gecko"
            "appName" -> "Netscape"
            else -> ""
        }
        val dlStr = dy + da

        val vmmxAssign = SECURE_VMMX_ASSIGN.find(source)
            ?: error("Missing Comix vmmx assignment")
        val vmmxBlock = source.substring(maxOf(0, vmmxAssign.range.first - 600), vmmxAssign.range.last + 1)
        val roundsMatch = SECURE_VMMX_ROUNDS.find(vmmxBlock) ?: error("Missing Comix vmmx rounds")
        val shiftMatch = SECURE_VMMX_SHIFTS.find(vmmxBlock) ?: error("Missing Comix vmmx shifts")
        val baseRounds = roundsMatch.groupValues[1].toInt()
        val modRounds = roundsMatch.groupValues[2].toUInt()

        val mnBytes = dtDecode(mnEncoded)
        val dlBytes = ByteArray(mnBytes.size) { i ->
            (mnBytes[i].toInt() xor dy[i % dy.length].code).toByte()
        }
        var t0 = u32le(dlBytes, 0)
        val rounds = baseRounds + (u32le(dlBytes, 4).toUInt() % modRounds).toInt()
        val op1 = shiftMatch.groupValues[2]
        val s1 = shiftMatch.groupValues[3].toInt()
        val op2 = shiftMatch.groupValues[4]
        val s2 = shiftMatch.groupValues[5].toInt()
        val op3 = shiftMatch.groupValues[6]
        val s3 = shiftMatch.groupValues[7].toInt()
        repeat(rounds) {
            t0 = applyShift(t0, op1, s1)
            t0 = applyShift(t0, op2, s2)
            t0 = applyShift(t0, op3, s3)
        }
        val vmmx = t0.toUInt().toString(16).padStart(8, '0')
        return dlStr + vmmx
    }

    private fun parseSecureReaderSpec(source: String): SecureReaderSpec {
        val dzMatch = SECURE_DZ_CTOR.find(source) ?: error("Missing Comix reader class")
        val dzName = dzMatch.groupValues[1]
        val protoPattern = Regex("\\b${Regex.escape(dzName)}\\.prototype\\.($JS_ID)\\s*=\\s*function\\s*\\([^)]*\\)\\s*\\{")
        val methods = linkedMapOf<String, String>()
        protoPattern.findAll(source).forEach { match ->
            val name = match.groupValues[1]
            val (body, _) = balancedBlock(source, match.range.last, '{', '}')
            methods[name] = body
        }
        val mU8 = methods.entries.firstOrNull { (_, body) ->
            READER_U8_BODY.containsMatchIn(body)
        }?.key ?: error("Missing Comix reader u8")
        val mU16 = methods.entries.firstOrNull { (_, body) ->
            READER_U16_BODY.containsMatchIn(body)
        }?.key ?: error("Missing Comix reader u16")
        val mI32 = methods.entries.firstOrNull { (_, body) ->
            READER_I32_BODY.containsMatchIn(body)
        }?.key ?: error("Missing Comix reader i32")
        val mU32 = methods.entries.firstOrNull { (_, body) ->
            READER_U32_BODY.containsMatchIn(body)
        }?.key ?: error("Missing Comix reader u32")
        val mF64 = methods.entries.firstOrNull { (_, body) ->
            body.contains("4503599627370496")
        }?.key ?: error("Missing Comix reader f64")
        val mVar = methods.entries.firstOrNull { (_, body) ->
            READER_VAR_BODY.containsMatchIn(body)
        }?.key ?: error("Missing Comix reader varint")
        val mStr = methods.entries.firstOrNull { (_, body) ->
            READER_STR_BODY.containsMatchIn(body) && !body.contains(">>>0||1")
        }?.key ?: error("Missing Comix reader str")
        val xorEntry = methods.entries.firstOrNull { (_, body) ->
            READER_XOR_STR_MUL.containsMatchIn(body)
        } ?: error("Missing Comix reader xorStr")
        val mXorStr = xorEntry.key
        val xorMulMatch = READER_XOR_STR_MUL.find(xorEntry.value)
            ?: error("Missing Comix reader xorStr multiplier")
        val strMul = xorMulMatch.groupValues[1].ifEmpty { xorMulMatch.groupValues[2] }.toLong().toInt()
        val xshM = SECURE_XOR_SHIFTS.find(xorEntry.value) ?: error("Missing Comix reader xor shifts")
        return SecureReaderSpec(
            mU8 = mU8,
            mU16 = mU16,
            mI32 = mI32,
            mU32 = mU32,
            mF64 = mF64,
            mVar = mVar,
            mStr = mStr,
            mXorStr = mXorStr,
            strMul = strMul,
            sxOp1 = xshM.groupValues[2],
            sx1 = xshM.groupValues[3].toInt(),
            sxOp2 = xshM.groupValues[4],
            sx2 = xshM.groupValues[5].toInt(),
            sxOp3 = xshM.groupValues[6],
            sx3 = xshM.groupValues[7].toInt(),
        )
    }

    private fun parseSecureDoTags(
        source: String,
        spec: SecureReaderSpec,
        intConstants: Map<String, Long>,
    ): Map<Int, DoTag> {
        val doMatch = Regex("function\\s+$JS_ID\\s*\\($JS_ID,$JS_ID,$JS_ID\\)\\s*\\{\\s*switch\\($JS_ID\\.${Regex.escape(spec.mU8)}\\(\\)\\)\\s*\\{")
            .find(source) ?: error("Missing Comix constant decoder")
        val (switchBody, _) = balancedBlock(source, doMatch.range.last, '{', '}')
        val cases = CASE_LABEL.findAll(switchBody).toList()
        val tags = mutableMapOf<Int, DoTag>()
        for (i in cases.indices) {
            val tag = resolveIntToken(cases[i].groupValues[1], intConstants)
                ?: error("Unresolved Comix constant tag: ${cases[i].groupValues[1]}")
            val start = cases[i].range.last + 1
            val end = if (i + 1 < cases.size) cases[i + 1].range.first else switchBody.length - 1
            val rawBody = switchBody.substring(start, end)
            val body = if (rawBody.trimStart().startsWith("default:")) {
                rawBody
            } else {
                rawBody.substringBefore("default:")
            }
            tags[tag] = when {
                RETURN_NULL.containsMatchIn(body) -> DoTag.NULL
                body.contains("return!1") -> DoTag.FALSE
                body.contains("return!0") -> DoTag.TRUE
                body.contains("BigInt(") -> DoTag.BIGINT
                body.contains(spec.mXorStr) -> DoTag.STRING
                body.contains("RegExp(") -> DoTag.REGEX
                body.contains("127?") -> DoTag.I8
                body.contains("32767?") -> DoTag.I16
                body.contains(spec.mI32) -> DoTag.I32
                body.contains(spec.mF64) -> DoTag.F64
                body.contains("length") -> DoTag.SUBFUNC
                else -> DoTag.UNDEF
            }
        }
        return tags
    }

    private fun parseSecureDkLayout(
        source: String,
        spec: SecureReaderSpec,
        intConstants: Map<String, Long>,
    ): SecureDkLayout {
        val dkStart = Regex("function\\s+$JS_ID\\s*\\($JS_ID,$JS_ID\\)\\s*\\{(?:let|var)\\s+($JS_ID);if\\([^)]*\\)\\1=$JS_ID;else\\{")
            .find(source) ?: error("Missing Comix bytecode parser")
        val readerVar = Regex.escape(dkStart.groupValues[1])
        val bracePos = source.indexOf('{', dkStart.range.first)
        val (dkBody, _) = balancedBlock(source, bracePos, '{', '}')

        val duMatch = Regex(
            "(?:let|var)\\s+($JS_ID)=(?:(\\d+)\\^$readerVar\\.${Regex.escape(spec.mU32)}\\(\\)|$readerVar\\.${Regex.escape(spec.mU32)}\\(\\)\\^(\\d+))" +
                ",($JS_ID)=$readerVar\\.${Regex.escape(spec.mVar)}\\(\\)" +
                ",($JS_ID)=$readerVar\\.${Regex.escape(spec.mVar)}\\(\\)",
        ).find(dkBody) ?: error("Missing Comix header flags")
        val duVar = duMatch.groupValues[1]
        val duXor = duMatch.groupValues[2].ifEmpty { duMatch.groupValues[3] }.toLong().toInt()
        val dlVar = duMatch.groupValues[4]
        val dxVar = duMatch.groupValues[5]
        val deVar = Regex("($JS_ID)=\\{\"__proto__\":null,(?:\"[012]\":(?:0|void 0),?){3}\\}")
            .find(dkBody)?.groupValues?.get(1) ?: error("Missing Comix header state")
        val t4T5Match = Regex("(?:let|var)\\s+($JS_ID)=$readerVar\\.${Regex.escape(spec.mVar)}\\(\\),$JS_ID=($JS_ID\\[[^\\]]+])\\|\\|0")
            .find(dkBody) ?: error("Missing Comix string seed slot")
        val t4Var = t4T5Match.groupValues[1]
        val t5Key = canonicalSlotKey(t4T5Match.groupValues[2])

        val hdrStart = dkBody.indexOf("$deVar=").takeIf { it >= 0 }
            ?: error("Missing Comix header section")
        val hdrEnd = dkBody.indexOf("Invalid array length", hdrStart).takeIf { it >= 0 }
            ?: error("Missing Comix header end")
        val hdrSrc = dkBody.substring(hdrStart, hdrEnd)
        val escapedDu = Regex.escape(duVar)
        val bitCheck = "(?:($INT_OR_ID)&$escapedDu|$escapedDu&($INT_OR_ID))"
        val ops = mutableListOf<HeaderReadOp>()
        Regex("$bitCheck\\)\\{(?:let|var)\\s+$JS_ID=$readerVar\\.${Regex.escape(spec.mVar)}\\(\\)")
            .findAll(hdrSrc).forEach { m ->
                val rawBit = m.groupValues[1].ifEmpty { m.groupValues[2] }
                val bit = resolveIntToken(rawBit, intConstants)
                    ?: error("Unresolved Comix header map bit: $rawBit")
                ops.add(HeaderReadOp(m.range.first, bit, isMap = true))
            }
        Regex("$bitCheck&&\\(([^=]+)=$readerVar\\.($JS_ID)\\(\\)\\)")
            .findAll(hdrSrc).forEach { m ->
                val rawBit = m.groupValues[1].ifEmpty { m.groupValues[2] }
                val bit = resolveIntToken(rawBit, intConstants)
                    ?: error("Unresolved Comix header field bit: $rawBit")
                ops.add(
                    HeaderReadOp(
                        pos = m.range.first,
                        bit = bit,
                        isMap = false,
                        lhs = m.groupValues[3],
                        method = m.groupValues[4],
                    ),
                )
            }
        ops.sortBy { it.pos }

        val t8T9Match = Regex(
            "(?:let|var)\\s+($JS_ID)=$readerVar\\.${Regex.escape(spec.mVar)}\\(\\),($JS_ID)=!!\\($bitCheck\\)",
        ).find(dkBody) ?: error("Missing Comix instruction mode flag")
        val t8Var = t8T9Match.groupValues[1]
        val t9Var = t8T9Match.groupValues[2]
        val t9RawBit = t8T9Match.groupValues[3].ifEmpty { t8T9Match.groupValues[4] }
        val t9Bit = resolveIntToken(t9RawBit, intConstants)
            ?: error("Unresolved Comix instruction mode bit: $t9RawBit")
        val t6Name = Regex("function\\s+($JS_ID)\\($JS_ID\\)\\{return $JS_ID\\.${Regex.escape(spec.mVar)}\\(1\\)-1\\|0\\}")
            .find(dkBody)?.groupValues?.get(1) ?: error("Missing Comix operand reader")
        val t7Name = Regex("function\\s+($JS_ID)\\($JS_ID\\)\\{(?:let|var)\\s+$JS_ID=$JS_ID\\.${Regex.escape(spec.mU8)}\\(\\);return $JS_ID<248")
            .find(dkBody)?.groupValues?.get(1) ?: error("Missing Comix opcode reader")

        val t9IfMatch = Regex("if\\(${Regex.escape(t9Var)}\\)\\{").find(dkBody)
            ?: error("Missing Comix compact instruction branch")
        val (t9IfBody, _) = balancedBlock(dkBody, t9IfMatch.range.last, '{', '}')
        val t9ForPos = t9IfBody.indexOf("for(").takeIf { it >= 0 }
            ?: error("Missing Comix compact instruction loop")
        val t9ForBrace = t9IfBody.indexOf('{', t9ForPos).takeIf { it >= 0 }
            ?: error("Missing Comix compact instruction loop body")
        val (t9LoopBody, _) = balancedBlock(t9IfBody, t9ForBrace, '{', '}')
        val t9Order = listOf(
            T9ReadOp.SKIP_LEB7 to t9LoopBody.indexOf(">=128"),
            T9ReadOp.T6 to t9LoopBody.indexOf("$t6Name("),
            T9ReadOp.T7 to t9LoopBody.indexOf("$t7Name("),
        ).also { pairs ->
            require(pairs.all { it.second >= 0 }) { "Missing Comix compact instruction reader op" }
        }.sortedBy { it.second }.map { it.first }

        val swMatch = Regex("switch\\(\\(([^)]+)\\)>>>0&3\\)\\{")
            .find(dkBody) ?: error("Missing Comix instruction order switch")
        val coeffs = mutableMapOf<String, Int>()
        SWITCH_TERM.findAll(swMatch.groupValues[1]).forEach { m ->
            if (m.groupValues[1].isNotEmpty()) {
                coeffs[m.groupValues[2]] = m.groupValues[1].toLong().toInt()
            } else {
                coeffs[m.groupValues[3]] = m.groupValues[4].toLong().toInt()
            }
        }
        val cDl = coeffs[dlVar] ?: error("Missing Comix switch coeff for dl")
        val cDx = coeffs[dxVar] ?: error("Missing Comix switch coeff for dx")
        val cT8 = coeffs[t8Var] ?: error("Missing Comix switch coeff for t8")
        val cT4 = coeffs[t4Var] ?: error("Missing Comix switch coeff for t4")

        val (swBody, _) = balancedBlock(dkBody, swMatch.range.last, '{', '}')
        val branches = mutableMapOf<Int, InsnOrder>()
        val branchMatches = BRANCH_LABEL.findAll(swBody).toList()
        for (i in branchMatches.indices) {
            val m = branchMatches[i]
            val key = m.groupValues[1].toIntOrNull() ?: -1
            val start = m.range.last + 1
            val end = if (i + 1 < branchMatches.size) branchMatches[i + 1].range.first else swBody.length - 1
            val body = swBody.substring(start, end)
            val loops = FOR_LOOP.findAll(body).count()
            val t6Pos = body.indexOf("$t6Name(")
            val t7Pos = body.indexOf("$t7Name(")
            branches[key] = if (loops == 2) {
                if (t6Pos < t7Pos) InsnOrder.T6_THEN_T7 else InsnOrder.T7_THEN_T6
            } else {
                if (t6Pos < t7Pos) InsnOrder.T6_T7 else InsnOrder.T7_T6
            }
        }
        return SecureDkLayout(
            duXor = duXor,
            deVar = deVar,
            t5Key = t5Key,
            headerOps = ops,
            t9Bit = t9Bit,
            t9Order = t9Order,
            cDl = cDl,
            cDx = cDx,
            cT8 = cT8,
            cT4 = cT4,
            branches = branches,
        )
    }

    private fun decodeBytecodeDefinitions(
        raw: ByteArray,
        spec: SecureReaderSpec,
        doTags: Map<Int, DoTag>,
        layout: SecureDkLayout,
    ): DecodedFunction? {
        val reader = ByteReader(raw)
        if (!reader.hasRemaining()) return null
        reader.u8()
        val du = layout.duXor xor reader.u32()
        val dl = reader.varInt(unsigned = false)
        val dx = reader.varInt(unsigned = false)
        var de1 = 0
        var de2 = 0
        var t5 = 0
        for (op in layout.headerOps) {
            if ((du and op.bit) == 0) continue
            if (op.isMap) {
                val count = reader.varInt(unsigned = false)
                repeat(count) {
                    reader.varInt(unsigned = false)
                    reader.varInt(unsigned = false)
                }
            } else {
                val value = if (op.method == spec.mVar) reader.varInt(unsigned = false) else reader.u32()
                val compactLhs = op.lhs.replace(WHITESPACE, "")
                when {
                    compactLhs == "${layout.deVar}[1]" -> de1 = value
                    compactLhs == "${layout.deVar}[2]" -> de2 = value
                    canonicalSlotKey(op.lhs) == layout.t5Key -> t5 = value
                }
            }
        }
        val t4 = reader.varInt(unsigned = false)
        if (t4 < 0 || t4 > MAX_POOL_SIZE) return null
        val pool = ArrayList<Any?>(t4)
        for (i in 0 until t4) {
            val tag = doTags[reader.u8()] ?: return null
            pool.add(
                when (tag) {
                    DoTag.NULL -> null
                    DoTag.UNDEF -> null
                    DoTag.FALSE -> false
                    DoTag.TRUE -> true
                    DoTag.I8 -> reader.i8()
                    DoTag.I16 -> reader.i16()
                    DoTag.I32 -> reader.i32()
                    DoTag.F64 -> reader.f64()
                    DoTag.STRING -> if (t5 != 0) reader.xorString(i, t5, spec) else reader.plainString()
                    DoTag.BIGINT -> reader.plainString()
                    DoTag.REGEX -> {
                        reader.plainString()
                        reader.plainString()
                        null
                    }
                    DoTag.SUBFUNC -> {
                        val len = reader.varInt(unsigned = false)
                        reader.skip(len)
                        null
                    }
                },
            )
        }
        val t8 = reader.varInt(unsigned = false)
        if (t8 < 0 || t8 > MAX_INSN_COUNT) return null
        val args = IntArray(t8)
        if ((du and layout.t9Bit) != 0) {
            for (i in 0 until t8) {
                for (step in layout.t9Order) {
                    when (step) {
                        T9ReadOp.SKIP_LEB7 -> reader.skipLeb7()
                        T9ReadOp.T6 -> args[i] = reader.t6()
                        T9ReadOp.T7 -> reader.t7()
                    }
                }
            }
        } else {
            val selector = ((layout.cDl * dl) xor (layout.cDx * dx) xor (layout.cT8 * t8) xor (layout.cT4 * t4)) and 3
            val order = layout.branches[selector] ?: layout.branches[-1] ?: return null
            when (order) {
                InsnOrder.T6_THEN_T7 -> {
                    for (i in 0 until t8) args[i] = reader.t6()
                    for (i in 0 until t8) reader.t7()
                }
                InsnOrder.T7_THEN_T6 -> {
                    for (i in 0 until t8) reader.t7()
                    for (i in 0 until t8) args[i] = reader.t6()
                }
                InsnOrder.T6_T7 -> {
                    for (i in 0 until t8) {
                        args[i] = reader.t6()
                        reader.t7()
                    }
                }
                InsnOrder.T7_T6 -> {
                    for (i in 0 until t8) {
                        reader.t7()
                        args[i] = reader.t6()
                    }
                }
            }
        }
        return DecodedFunction(pool, args, listOf(de1, de2, 0).distinct())
    }

    private fun extractChunkDefinitions(
        args: IntArray,
        pool: List<Any?>,
        keyXor: Int,
    ): List<ChunkDefinition> {
        val result = mutableListOf<ChunkDefinition>()
        var id: String? = null
        var start: Int? = null
        var mask: Int? = null
        var enc: Int? = null
        var prev: Any? = null
        for (arg in args) {
            val idx = if (arg >= 0) arg xor keyXor else -1
            val value = if (idx in pool.indices) pool[idx] else null
            when (value) {
                "id" -> id = prev as? String
                "start" -> start = (prev as? Number)?.toInt()
                "mask" -> mask = (prev as? Number)?.toInt()
                "enc" -> enc = (prev as? Number)?.toInt()
                else -> if (value != null) prev = value
            }
            if (id != null && start != null && mask != null && enc != null) {
                result.add(ChunkDefinition(id, start, mask, enc))
                id = null
                start = null
                mask = null
                enc = null
            }
        }
        return result
    }

    private fun assembleMaterial(
        definitions: List<ChunkDefinition>,
        values: Map<String, Any>,
    ): Pair<ByteArray, Boolean> {
        val material = ByteArray(MATERIAL_SIZE)
        val written = BooleanArray(MATERIAL_SIZE)
        definitions.forEach { def ->
            val sourceValue = values[def.id] ?: return material to false
            val decoded = when (def.enc) {
                1 -> (sourceValue as? String)?.map { it.code - 33 } ?: return material to false
                2 -> when (sourceValue) {
                    is List<*> -> sourceValue.drop(1).map { (it as Number).toInt() }
                    is String -> sourceValue.drop(1).map { it.code }
                    else -> return material to false
                }
                else -> when (sourceValue) {
                    is List<*> -> sourceValue.map { (it as Number).toInt() }
                    is String -> sourceValue.map { it.code }
                    else -> return material to false
                }
            }
            if (def.start < 0 || def.start + decoded.size > MATERIAL_SIZE) return material to false
            decoded.forEachIndexed { index, value ->
                val pos = def.start + index
                material[pos] = (value xor def.mask).toByte()
                written[pos] = true
            }
        }
        return material to written.all { it }
    }

    private fun createDecoder(source: String): (Int) -> String {
        val prelude = PRELUDE.find(source) ?: error("Missing Comix decoder prelude")
        val decoderName = prelude.groupValues[1]
        val tableName = prelude.groupValues[2]
        val arrayPattern = Regex("function $tableName\\(\\)\\{const \\w+=\\[")
        val arrayStart = (arrayPattern.find(source) ?: error("Missing Comix string table")).range.last
        val (arrayText, _) = balancedBlock(source, arrayStart, '[', ']')
        val words = arrayText.toJsonElement().array()?.mapNotNull { it.text() }.orEmpty()
        require(words.isNotEmpty()) { "Missing Comix string table" }
        val prefix = source.substringBefore("import{")
        val rotation = ROTATION.find(prefix) ?: error("Missing Comix rotation")
        val target = rotation.groupValues[1].toDouble()
        val expression = rotation.groupValues[2]
        val offsetPattern = Regex("function $decoderName\\([^)]*\\)\\{[^}]*?-=(\\d+)")
        val offset = (offsetPattern.find(source) ?: error("Missing Comix decoder offset")).groupValues[1].toInt()
        return alignStringRotation(words, offset, target, expression, rawStrings = false, anchorLeading = false)
    }

    private fun alignStringRotation(
        words: List<String>,
        offset: Int,
        target: Double,
        expression: String,
        rawStrings: Boolean,
        anchorLeading: Boolean,
    ): (Int) -> String {
        repeat(words.size) { shift ->
            val shifted = words.drop(shift) + words.take(shift)
            val decode = { index: Int ->
                val raw = shifted.getOrNull(index - offset).orEmpty()
                if (rawStrings) raw else if (raw.isEmpty()) "" else decodeString(raw)
            }
            if (runCatching { abs(Expression(expression, decode, anchorLeading).evaluate() - target) < 0.000001 }.getOrDefault(false)) {
                return decode
            }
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

    private fun parseDefinitions(source: String, decode: (Int) -> String, chunkNames: String): List<ChunkDefinition> {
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
        return chunkNames.split(',').map { it.trim() }.map { name ->
            val map = definitions.getValue(name)
            ChunkDefinition(
                id = map.getValue("id"),
                start = map.getValue("start").toInt(),
                mask = map.getValue("mask").toInt(),
                enc = map.getValue("enc").toInt(),
            )
        }
    }

    private fun readJsString(source: String, start: Int): Pair<String, Int> {
        val quote = source[start]
        val sb = StringBuilder()
        var index = start + 1
        while (index < source.length) {
            val ch = source[index++]
            if (ch == quote) return sb.toString() to index
            if (ch != '\\') {
                sb.append(ch)
                continue
            }
            if (index >= source.length) break
            when (val esc = source[index++]) {
                '\\' -> sb.append('\\')
                '"' -> sb.append('"')
                '\'' -> sb.append('\'')
                'n' -> sb.append('\n')
                'r' -> sb.append('\r')
                't' -> sb.append('\t')
                'b' -> sb.append('\b')
                'f' -> sb.append('\u000C')
                'v' -> sb.append('\u000B')
                '0' -> sb.append('\u0000')
                'x' -> {
                    sb.append(source.substring(index, index + 2).toInt(16).toChar())
                    index += 2
                }
                'u' -> {
                    if (source.getOrNull(index) == '{') {
                        val end = source.indexOf('}', index + 1)
                        val cp = source.substring(index + 1, end).toInt(16)
                        sb.appendCodePoint(cp)
                        index = end + 1
                    } else {
                        sb.append(source.substring(index, index + 4).toInt(16).toChar())
                        index += 4
                    }
                }
                else -> sb.append(esc)
            }
        }
        error("Unterminated Comix JS string")
    }

    private fun balancedBlock(source: String, start: Int, open: Char, close: Char): Pair<String, Int> {
        var depth = 0
        var index = start
        while (index < source.length) {
            when (source[index]) {
                '"', '\'' -> index = readJsString(source, index).second
                open -> {
                    depth += 1
                    index += 1
                }
                close -> {
                    depth -= 1
                    index += 1
                    if (depth == 0) return source.substring(start, index) to index
                }
                else -> index += 1
            }
        }
        error("Unclosed Comix data block")
    }

    private fun parseSecureIntConstants(source: String): Map<String, Long> {
        val values = mutableMapOf<String, Long?>()
        SECURE_INT_DECL.findAll(source).forEach { m ->
            val name = m.groupValues[1]
            val parsed = parseIntLiteral(m.groupValues[2]) ?: return@forEach
            val existing = values[name]
            when {
                !values.containsKey(name) -> values[name] = parsed
                existing != null && existing != parsed -> values[name] = null
            }
        }
        return buildMap {
            values.forEach { (k, v) -> if (v != null) put(k, v) }
        }
    }

    private fun parseIntLiteral(token: String): Long? = when {
        token.startsWith("0x", ignoreCase = true) -> token.substring(2).toLongOrNull(16)
        else -> token.toLongOrNull()
    }

    private fun resolveIntToken(token: String, intConstants: Map<String, Long>): Int? =
        (parseIntLiteral(token) ?: intConstants[token])?.toInt()

    private fun extractVmCall(body: String): Pair<String, List<String>>? {
        val match = VM_RETURN_CALL.find(body) ?: return null
        val (argsBlock, _) = balancedBlock(body, match.range.last, '(', ')')
        return match.groupValues[1] to splitTopLevelArgs(argsBlock.substring(1, argsBlock.length - 1))
    }

    private fun splitTopLevelArgs(argsText: String): List<String> {
        val result = mutableListOf<String>()
        var depthParen = 0
        var depthBrace = 0
        var depthBracket = 0
        var start = 0
        var i = 0
        while (i < argsText.length) {
            when (argsText[i]) {
                '"', '\'' -> i = readJsString(argsText, i).second
                '(' -> {
                    depthParen += 1
                    i += 1
                }
                ')' -> {
                    depthParen -= 1
                    i += 1
                }
                '{' -> {
                    depthBrace += 1
                    i += 1
                }
                '}' -> {
                    depthBrace -= 1
                    i += 1
                }
                '[' -> {
                    depthBracket += 1
                    i += 1
                }
                ']' -> {
                    depthBracket -= 1
                    i += 1
                }
                ',' -> {
                    if (depthParen == 0 && depthBrace == 0 && depthBracket == 0) {
                        result.add(argsText.substring(start, i).trim())
                        start = i + 1
                    }
                    i += 1
                }
                else -> i += 1
            }
        }
        if (start <= argsText.length) {
            val tail = argsText.substring(start).trim()
            if (tail.isNotEmpty() || result.isNotEmpty()) result.add(tail)
        }
        return result
    }

    private fun canonicalSlotKey(expr: String): String {
        val open = expr.indexOf('[')
        val close = expr.lastIndexOf(']')
        if (open < 0 || close <= open) return expr.replace(WHITESPACE, "")
        val arrayName = expr.substring(0, open).trim()
        val inner = expr.substring(open + 1, close)
        val tokens = SLOT_TOKEN.findAll(inner).map { it.value }.sorted().joinToString(",")
        return "$arrayName[$tokens]"
    }

    private fun u32le(bytes: ByteArray, offset: Int): Int {
        fun b(i: Int): Int = if (i < bytes.size) bytes[i].toInt() and 0xff else 0
        return b(offset) or (b(offset + 1) shl 8) or (b(offset + 2) shl 16) or (b(offset + 3) shl 24)
    }

    private fun applyShift(value: Int, op: String, shift: Int): Int =
        if (op == "<<") value xor (value shl shift) else value xor (value ushr shift)

    private fun jsNumber(value: String, anchorLeading: Boolean): Double {
        val pattern = if (anchorLeading) LEADING_ANCHORED_NUMBER else LEADING_NUMBER
        val number = pattern.find(value.trimStart())?.value ?: return Double.NaN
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
        private val anchorLeading: Boolean = false,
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
            while (index < text.length && (text[index].isLetterOrDigit() || text[index] == '_' || text[index] == '$')) {
                index += 1
            }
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
                    jsNumber(decoded, anchorLeading)
                }
            }
        }

        private fun consume(expected: Char): Boolean {
            if (index >= text.length || text[index] != expected) return false
            index += 1
            return true
        }
    }

    private class ByteReader(private val bytes: ByteArray) {
        private var pos = 0

        fun hasRemaining(): Boolean = pos < bytes.size

        fun u8(): Int = bytes[pos++].toInt() and 0xff

        fun i8(): Int = bytes[pos++].toInt()

        fun u16(): Int = u8() or (u8() shl 8)

        fun i16(): Int {
            val v = u16()
            return if (v > 32767) v - 65536 else v
        }

        fun i32(): Int = u16() or (u16() shl 16)

        fun u32(): Int = i32()

        fun f64(): Double {
            val lo = i32().toLong() and 0xffffffffL
            val hi = i32().toLong() shl 32
            return Double.fromBits(hi or lo)
        }

        fun varInt(unsigned: Boolean): Int {
            var value = 0
            var shift = 0
            var b: Int
            do {
                b = u8()
                value = value or ((b and 0x7f) shl shift)
                shift += 7
            } while (b >= 128)
            return if (unsigned) value else (value ushr 1) xor -(value and 1)
        }

        fun skipLeb7() {
            while (u8() >= 128) Unit
        }

        fun t6(): Int = varInt(unsigned = true) - 1

        fun t7(): Int {
            val b = u8()
            return if (b < 248) b else 248 + (((b - 248) shl 8) or u8())
        }

        fun skip(count: Int) {
            pos += count
        }

        fun plainString(): String {
            val len = varInt(unsigned = false)
            val result = String(bytes, pos, len, Charsets.UTF_8)
            pos += len
            return result
        }

        fun xorString(idx: Int, seed: Int, spec: SecureReaderSpec): String {
            val len = varInt(unsigned = false)
            var x = seed xor (spec.strMul * idx)
            if (x == 0) x = 1
            val out = ByteArray(len)
            for (i in 0 until len) {
                x = applyShift(x, spec.sxOp1, spec.sx1)
                x = applyShift(x, spec.sxOp2, spec.sx2)
                x = applyShift(x, spec.sxOp3, spec.sx3)
                out[i] = (u8() xor (x and 0xff)).toByte()
            }
            return String(out, Charsets.UTF_8)
        }
    }

    private data class ChunkDefinition(
        val id: String,
        val start: Int,
        val mask: Int,
        val enc: Int,
    )

    private data class SecureReaderSpec(
        val mU8: String,
        val mU16: String,
        val mI32: String,
        val mU32: String,
        val mF64: String,
        val mVar: String,
        val mStr: String,
        val mXorStr: String,
        val strMul: Int,
        val sxOp1: String,
        val sx1: Int,
        val sxOp2: String,
        val sx2: Int,
        val sxOp3: String,
        val sx3: Int,
    )

    private data class HeaderReadOp(
        val pos: Int,
        val bit: Int,
        val isMap: Boolean,
        val lhs: String = "",
        val method: String = "",
    )

    private data class SecureDkLayout(
        val duXor: Int,
        val deVar: String,
        val t5Key: String,
        val headerOps: List<HeaderReadOp>,
        val t9Bit: Int,
        val t9Order: List<T9ReadOp>,
        val cDl: Int,
        val cDx: Int,
        val cT8: Int,
        val cT4: Int,
        val branches: Map<Int, InsnOrder>,
    )

    private enum class T9ReadOp {
        SKIP_LEB7,
        T6,
        T7,
    }

    private data class DecodedFunction(
        val pool: List<Any?>,
        val args: IntArray,
        val keyCandidates: List<Int>,
    )

    private enum class DoTag {
        NULL,
        UNDEF,
        FALSE,
        TRUE,
        I8,
        I16,
        I32,
        F64,
        STRING,
        BIGINT,
        REGEX,
        SUBFUNC,
    }

    private enum class InsnOrder {
        T6_THEN_T7,
        T7_THEN_T6,
        T6_T7,
        T7_T6,
    }

    private const val MATERIAL_SIZE = 1088
    private const val MAX_POOL_SIZE = 8192
    private const val MAX_INSN_COUNT = 65536
    private const val MATERIAL_INIT = "new Uint8Array(1088)"
    private const val CUSTOM_ALPHABET = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+/="
    private const val STANDARD_ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="
    private const val JS_ID = "[\\w\$]+"
    private const val INT_OR_ID = "(?:0x[0-9a-fA-F]+|\\d+|$JS_ID)"
    private val REQUIRED_DEFINITION_KEYS = listOf("id", "start", "mask", "enc")
    private val PRELUDE = Regex("^const \\w+=(\\w+);!function\\(\\)\\{const \\w+=\\w+,\\w+=(\\w+)\\(\\);")
    private val ROTATION = Regex("if\\((\\d+)===([\\s\\S]*)\\)break")
    private val PROPERTY_ASSIGNMENT = Regex("(\\w+)\\[\\w+\\((\\d+)\\)]=(\\d+)")
    private val ID_ASSIGNMENT = Regex("(\\w+)\\.id=\\w+\\((\\d+)\\)")
    private val CHUNKS = Regex("var (\\w+)=\\[(\\w+(?:,\\w+)+)]")
    private val VALUE_TABLE = Regex("function \\w+\\([^)]*\\)\\{const \\w+=\\w+,\\w+=(\\w+)\\[\\w+]")
    private val KEY_ID = Regex("const \\w+=\\{\\};\\w+\\[\\w+\\((\\d+)\\)]=\\w+\\((\\d+)\\)")
    private val LEADING_NUMBER = Regex("[+-]?\\d+")
    private val LEADING_ANCHORED_NUMBER = Regex("^[+-]?\\d+")
    private val SECURE_EXPORT = Regex(
        "\\{\\s*(?:[\"']?kid[\"']?\\s*:\\s*[\"']([^\"']+)[\"']\\s*,\\s*[\"']?material[\"']?\\s*:\\s*($JS_ID)|" +
            "[\"']?material[\"']?\\s*:\\s*($JS_ID)\\s*,\\s*[\"']?kid[\"']?\\s*:\\s*[\"']([^\"']+)[\"'])\\s*\\}",
    )
    private val CAPTURE_VALUE = Regex("\"value\"\\s*:\\s*($JS_ID)")
    private val CAPTURE_RETURN = Regex("return\\s+($JS_ID)\\s*\\}")
    private val CAPTURE_ARRAY = Regex(":\\s*\\[($JS_ID(?:,$JS_ID)*)]")
    private val VM_RETURN_CALL = Regex("return\\s+($JS_ID)\\s*\\(")
    private val SECURE_INT_DECL = Regex("(?:^|[;,{\\s]|(?:var|let|const)\\s+)($JS_ID)=(0x[0-9a-fA-F]+|\\d+)(?=[,;})\\s])")
    private val SECURE_VMM_GETTER = Regex("function\\s+($JS_ID)\\(($JS_ID),$JS_ID\\)\\{return\\s+(?:\\2-=|\\2=\\2-)(\\d+),($JS_ID)\\(\\)\\[\\2]\\}")
    private val SECURE_MN_INIT = Regex("(?:(?:var|let|const)\\s+|,)($JS_ID)=($JS_ID)\\[(\\d+)][,;]\\2\\[\\3]=null")
    private val CALL_ARG_INT = Regex("\\((\\d+)\\)")
    private val SECURE_CUSTOM_B64 = Regex("for\\((?:var|let|const)\\s+$JS_ID=[\"']([^\"']{64})[\"'],$JS_ID=new\\s+$JS_ID\\(128\\)")
    private val SECURE_DF = Regex(
        "function\\s+($JS_ID)\\(\\)\\{(?:var|let|const)\\s+($JS_ID)=(\\d+),($JS_ID)=(\\d+);" +
            "return\\s+\\2=\\(\\(\\2\\^=\\2>>>(\\d+)\\)\\*(?:65535&\\4|\\4&65535)\\+\\(\\2\\*\\(\\4>>>16\\)<<16\\)\\|0\\)>>>0," +
            "\\2=\\(\\(\\2\\^=\\2>>>(\\d+)\\)\\*(?:65535&\\(\\4=(\\d+)\\)|\\(\\4=(\\d+)\\)&65535)\\+\\(\\2\\*\\(\\4>>>16\\)<<16\\)\\|0\\)>>>0," +
            "\\(\\2\\^=\\2>>>(\\d+)\\)>>>0\\}",
    )
    private val SECURE_NAV_PROP = Regex("navigator\\.(\\w+)")
    private val SECURE_VMMX_ASSIGN = Regex("\\.$JS_ID=\\(\"00000000\"\\+$JS_ID\\)\\.slice\\(-8\\)")
    private val SECURE_VMMX_ROUNDS = Regex("=(\\d+)\\+\\(\\(\\([\\s\\S]*?>>>0\\)%(\\d+)")
    private val SECURE_VMMX_SHIFTS = Regex("($JS_ID)\\^=\\1(<<|>>>)(\\d+),\\1\\^=\\1(<<|>>>)(\\d+),\\1\\^=\\1(<<|>>>)(\\d+)")
    private val SECURE_DZ_CTOR = Regex("function\\s+($JS_ID)\\($JS_ID\\)\\{this\\.($JS_ID)=$JS_ID,this\\.($JS_ID)=0\\}")
    private val READER_U8_BODY = Regex("this\\.$JS_ID\\[this\\.$JS_ID\\+\\+]")
    private val READER_U16_BODY = Regex("return\\s+this\\.$JS_ID\\(\\)\\|this\\.$JS_ID\\(\\)<<8\\}")
    private val READER_I32_BODY = Regex("return\\s+this\\.$JS_ID\\(\\)\\|this\\.$JS_ID\\(\\)<<16\\}")
    private val READER_U32_BODY = Regex("return\\s+this\\.$JS_ID\\(\\)>>>0\\}")
    private val READER_VAR_BODY = Regex("127&$JS_ID\\)<<$JS_ID,$JS_ID\\+=7")
    private val READER_STR_BODY = Regex("(?:let|var)\\s+$JS_ID=this\\.$JS_ID\\(\\),$JS_ID=this\\.$JS_ID,$JS_ID=this\\.$JS_ID,$JS_ID=$JS_ID\\+$JS_ID;if\\($JS_ID>$JS_ID\\.length\\)throw")
    private val READER_XOR_STR_MUL = Regex("(?:\\^(\\d+)\\*$JS_ID|(\\d+)\\*$JS_ID\\^$JS_ID)\\)>>>0\\|\\|1")
    private val SECURE_XOR_SHIFTS = Regex("($JS_ID)\\^\\1(<<|>>>)(\\d+)\\)>>>0\\)\\^\\1(<<|>>>)(\\d+)\\)>>>0\\)\\^\\1(<<|>>>)(\\d+)")
    private val CASE_LABEL = Regex("case\\s+($INT_OR_ID):")
    private val RETURN_NULL = Regex("return\\s+null\\b")
    private val BRANCH_LABEL = Regex("(?:case\\s+(\\d+)|default):")
    private val SWITCH_TERM = Regex("(\\d+)\\*($JS_ID)|($JS_ID)\\*(\\d+)")
    private val FOR_LOOP = Regex("for\\(")
    private val SLOT_TOKEN = Regex("[\\w\$]+")
    private val WHITESPACE = Regex("\\s+")
}
