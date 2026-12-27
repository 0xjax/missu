package comic

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	comixMaxPoolSize   = 8192
	comixMaxInsnCount  = 65536
	comixMaterialInit  = "new Uint8Array(1088)"
	comixCustomAlpha   = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+/="
	comixStandardAlpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="
	comixJSID          = `[\w$]+`
	comixIntOrID       = `(?:0x[0-9a-fA-F]+|\d+|` + comixJSID + `)`
)

var (
	comixRequiredDefKeys = []string{"id", "start", "mask", "enc"}

	comixPreludeRe        = regexp.MustCompile(`^const \w+=(\w+);!function\(\)\{const \w+=\w+,\w+=(\w+)\(\);`)
	comixRotationRe       = regexp.MustCompile(`if\((\d+)===([\s\S]*)\)break`)
	comixPropAssignRe     = regexp.MustCompile(`(\w+)\[\w+\((\d+)\)]=(\d+)`)
	comixIDAssignRe       = regexp.MustCompile(`(\w+)\.id=\w+\((\d+)\)`)
	comixChunksRe         = regexp.MustCompile(`var (\w+)=\[(\w+(?:,\w+)+)]`)
	comixValueTableRe     = regexp.MustCompile(`function \w+\([^)]*\)\{const \w+=\w+,\w+=(\w+)\[\w+]`)
	comixKeyIDRe          = regexp.MustCompile(`const \w+=\{\};\w+\[\w+\((\d+)\)]=\w+\((\d+)\)`)
	comixLeadingNumRe     = regexp.MustCompile(`[+-]?\d+`)
	comixLeadingAnchorRe  = regexp.MustCompile(`^[+-]?\d+`)
	comixSecureExportRe   = regexp.MustCompile(`\{\s*(?:["']?kid["']?\s*:\s*["']([^"']+)["']\s*,\s*["']?material["']?\s*:\s*(` + comixJSID + `)|["']?material["']?\s*:\s*(` + comixJSID + `)\s*,\s*["']?kid["']?\s*:\s*["']([^"']+)["'])\s*\}`)
	comixCaptureValueRe   = regexp.MustCompile(`"value"\s*:\s*(` + comixJSID + `)`)
	comixCaptureReturnRe  = regexp.MustCompile(`return\s+(` + comixJSID + `)\s*\}`)
	comixCaptureArrayRe   = regexp.MustCompile(`:\s*\[(` + comixJSID + `(?:,` + comixJSID + `)*)]`)
	comixVMReturnCallRe   = regexp.MustCompile(`return\s+(` + comixJSID + `)\s*\(`)
	comixSecureIntDeclRe  = regexp.MustCompile(`(?:^|[;,{\s]|(?:var|let|const)\s+)(` + comixJSID + `)=(0x[0-9a-fA-F]+|\d+)`)
	comixSecureVmmGetRe   = regexp.MustCompile(`function\s+(` + comixJSID + `)\((` + comixJSID + `),` + comixJSID + `\)\{return\s+(` + comixJSID + `)(?:-=|=([` + `\w$` + `]+)-)(\d+),(` + comixJSID + `)\(\)\[(` + comixJSID + `)]\}`)
	comixSecureMNInitRe   = regexp.MustCompile(`(?:(?:var|let|const)\s+|,)(` + comixJSID + `)=(` + comixJSID + `)\[(\d+)][,;](` + comixJSID + `)\[(\d+)]=null`)
	comixCallArgIntRe     = regexp.MustCompile(`\((\d+)\)`)
	comixSecureCustomB64  = regexp.MustCompile(`for\((?:var|let|const)\s+` + comixJSID + `=["']([^"']{64})["'],` + comixJSID + `=new\s+` + comixJSID + `\(128\)`)
	comixSecureDFRe       = regexp.MustCompile(
		`function\s+(` + comixJSID + `)\(\)\{(?:var|let|const)\s+(` + comixJSID + `)=(\d+),(` + comixJSID + `)=(\d+);` +
			`return\s+(` + comixJSID + `)=\(\((` + comixJSID + `)\^=(` + comixJSID + `)>>>(\d+)\)\*\(?(?:65535&(` + comixJSID + `)|(` + comixJSID + `)&65535)\)?\+\((` + comixJSID + `)\*\((` + comixJSID + `)>>>16\)<<16\)\|0\)>>>0,` +
			`(` + comixJSID + `)=\(\((` + comixJSID + `)\^=(` + comixJSID + `)>>>(\d+)\)\*\(?(?:65535&\((` + comixJSID + `)=(\d+)\)|\((` + comixJSID + `)=(\d+)\)&65535)\)?\+\((` + comixJSID + `)\*\((` + comixJSID + `)>>>16\)<<16\)\|0\)>>>0,` +
			`\((` + comixJSID + `)\^=(` + comixJSID + `)>>>(\d+)\)>>>0\}`,
	)
	comixSecureNavPropRe    = regexp.MustCompile(`navigator\.(\w+)`)
	comixSecureVmmxAssignRe = regexp.MustCompile(`\.` + comixJSID + `=\("00000000"\+` + comixJSID + `\)\.slice\(-8\)`)
	comixSecureVmmxRoundsRe = regexp.MustCompile(`=(\d+)\+\(\(\([\s\S]*?>>>0\)%(\d+)`)
	comixSecureVmmxShiftsRe = regexp.MustCompile(`(` + comixJSID + `)\^=(` + comixJSID + `)(<<|>>>)(\d+),(` + comixJSID + `)\^=(` + comixJSID + `)(<<|>>>)(\d+),(` + comixJSID + `)\^=(` + comixJSID + `)(<<|>>>)(\d+)`)
	comixSecureDZCtorRe     = regexp.MustCompile(`function\s+(` + comixJSID + `)\(` + comixJSID + `\)\{this\.(` + comixJSID + `)=` + comixJSID + `,this\.(` + comixJSID + `)=0\}`)
	comixReaderU8Re         = regexp.MustCompile(`this\.` + comixJSID + `\[this\.` + comixJSID + `\+\+]`)
	comixReaderU16Re        = regexp.MustCompile(`return\s+this\.` + comixJSID + `\(\)\|this\.` + comixJSID + `\(\)<<8\}`)
	comixReaderI32Re        = regexp.MustCompile(`return\s+this\.` + comixJSID + `\(\)\|this\.` + comixJSID + `\(\)<<16\}`)
	comixReaderU32Re        = regexp.MustCompile(`return\s+this\.` + comixJSID + `\(\)>>>0\}`)
	comixReaderVarRe        = regexp.MustCompile(`127&` + comixJSID + `\)<<` + comixJSID + `,` + comixJSID + `\+=7`)
	comixReaderStrRe        = regexp.MustCompile(`(?:let|var)\s+` + comixJSID + `=this\.` + comixJSID + `\(\),` + comixJSID + `=this\.` + comixJSID + `,` + comixJSID + `=this\.` + comixJSID + `,` + comixJSID + `=` + comixJSID + `\+` + comixJSID + `;if\(` + comixJSID + `>` + comixJSID + `\.length\)throw`)
	comixReaderXorMulRe     = regexp.MustCompile(`(?:\^(\d+)\*` + comixJSID + `|(\d+)\*` + comixJSID + `\^` + comixJSID + `)\)>>>0\|\|1`)
	comixSecureXorShiftsRe  = regexp.MustCompile(`(` + comixJSID + `)\^(` + comixJSID + `)(<<|>>>)(\d+)\)>>>0\)\^(` + comixJSID + `)(<<|>>>)(\d+)\)>>>0\)\^(` + comixJSID + `)(<<|>>>)(\d+)`)
	comixCaseLabelRe        = regexp.MustCompile(`case\s+(` + comixIntOrID + `):`)
	comixReturnNullRe       = regexp.MustCompile(`return\s+null\b`)
	comixBranchLabelRe      = regexp.MustCompile(`(?:case\s+(\d+)|default):`)
	comixSwitchTermRe       = regexp.MustCompile(`(\d+)\*(` + comixJSID + `)|(` + comixJSID + `)\*(\d+)`)
	comixForLoopRe          = regexp.MustCompile(`for\(`)
	comixSlotTokenRe        = regexp.MustCompile(`[\w$]+`)
	comixWhitespaceRe       = regexp.MustCompile(`\s+`)
)

// ParseComixMaterial 静态解析 Comix 的 `apicore-*.js`（传统混淆）或 `secure-*.js`（VM 字节码混淆），
// 提取 1088 字节签名材料与 kid，不执行任何 JavaScript 引擎。
func ParseComixMaterial(source string) (ComixMaterial, error) {
	if strings.Contains(source, comixMaterialInit) {
		return parseComixLegacy(source)
	}
	return parseComixSecure(source)
}

func parseComixLegacy(source string) (ComixMaterial, error) {
	decoder, err := createLegacyDecoder(source)
	if err != nil {
		return ComixMaterial{}, err
	}
	materialStart := strings.Index(source, comixMaterialInit)
	if materialStart < 0 {
		return ComixMaterial{}, errors.New("missing Comix material size")
	}
	allChunks := comixChunksRe.FindAllStringSubmatchIndex(source[:materialStart], -1)
	if len(allChunks) == 0 {
		return ComixMaterial{}, errors.New("missing Comix chunks")
	}
	chunksLoc := allChunks[len(allChunks)-1]
	chunkNames := source[chunksLoc[4]:chunksLoc[5]]
	block := source[chunksLoc[1]:materialStart]

	vtMatch := comixValueTableRe.FindStringSubmatch(block)
	if len(vtMatch) < 2 {
		return ComixMaterial{}, errors.New("missing Comix value table")
	}
	values, err := parseLegacyValues(source, decoder, vtMatch[1])
	if err != nil {
		return ComixMaterial{}, err
	}
	definitions, err := parseLegacyDefinitions(source, decoder, chunkNames)
	if err != nil {
		return ComixMaterial{}, err
	}
	material, _ := assembleComixMaterial(definitions, values)
	keyIDMatch := comixKeyIDRe.FindStringSubmatch(block)
	if len(keyIDMatch) < 3 {
		return ComixMaterial{}, errors.New("missing Comix key id")
	}
	k1, err := strconv.Atoi(keyIDMatch[1])
	if err != nil {
		return ComixMaterial{}, err
	}
	k2, err := strconv.Atoi(keyIDMatch[2])
	if err != nil {
		return ComixMaterial{}, err
	}
	if decoder(k1) != "kid" {
		return ComixMaterial{}, fmt.Errorf("unexpected Comix key id label: %q", decoder(k1))
	}
	return ComixMaterial{Bytes: material, KeyID: decoder(k2)}, nil
}

// parseComixSecure 静态解码 2026-12 起 comix.li 迁移至 VM 混淆模块 `secure-*.js` 的字节码。
func parseComixSecure(source string) (ComixMaterial, error) {
	fLoc := comixSecureExportRe.FindStringSubmatchIndex(source)
	if fLoc == nil {
		return ComixMaterial{}, errors.New("missing Comix secure export")
	}
	sub := func(idx int) string {
		s, e := fLoc[idx*2], fLoc[idx*2+1]
		if s < 0 || e < 0 {
			return ""
		}
		return source[s:e]
	}
	kid := sub(1)
	if kid == "" {
		kid = sub(4)
	}
	eFn := sub(2)
	if eFn == "" {
		eFn = sub(3)
	}
	fPos := fLoc[0]

	eHeaderRe := regexp.MustCompile(`(?:function\s+` + regexp.QuoteMeta(eFn) + `\s*\(\s*\)|(?:var|let|const|,)\s*` + regexp.QuoteMeta(eFn) + `\s*=\s*function\s*\(\s*\))\s*\{`)
	eHeaderLoc := eHeaderRe.FindStringIndex(source)
	if eHeaderLoc == nil {
		return ComixMaterial{}, errors.New("missing Comix material function")
	}
	eBody, _, err := balancedBlock(source, eHeaderLoc[1]-1, '{', '}')
	if err != nil {
		return ComixMaterial{}, err
	}

	excluded := map[string]bool{
		eFn: true, "void": true, "this": true, "arguments": true,
		"Object": true, "true": true, "false": true, "null": true, "undefined": true,
	}
	captured := newOrderedSet()
	for _, m := range comixCaptureValueRe.FindAllStringSubmatch(eBody, -1) {
		if !excluded[m[1]] {
			captured.add(m[1])
		}
	}
	for _, m := range comixCaptureReturnRe.FindAllStringSubmatch(eBody, -1) {
		if !excluded[m[1]] {
			captured.add(m[1])
		}
	}
	for _, m := range comixCaptureArrayRe.FindAllStringSubmatch(eBody, -1) {
		for _, tok := range strings.Split(m[1], ",") {
			t := strings.TrimSpace(tok)
			if t != "" && !excluded[t] {
				captured.add(t)
			}
		}
	}
	if len(captured.items) == 0 {
		return ComixMaterial{}, errors.New("missing Comix material captures")
	}

	intConstants := parseSecureIntConstants(source)
	vmFn, eArgs, ok := extractVMCall(eBody)
	if !ok {
		return ComixMaterial{}, errors.New("missing Comix vm entry call")
	}

	var cVar string
	var cArgs []string
	aCandidates := newOrderedSet()
	for _, cand := range captured.items {
		cHeaderRe := regexp.MustCompile(`function\s+` + regexp.QuoteMeta(cand) + `\s*\([^)]*\)\s*\{`)
		cHeaderLoc := cHeaderRe.FindStringIndex(source)
		if cHeaderLoc == nil {
			continue
		}
		cBody, _, bErr := balancedBlock(source, cHeaderLoc[1]-1, '{', '}')
		if bErr != nil {
			continue
		}
		var arrayCaptures []string
		for _, m := range comixCaptureArrayRe.FindAllStringSubmatch(cBody, -1) {
			for _, tok := range strings.Split(m[1], ",") {
				t := strings.TrimSpace(tok)
				if t != "" && !excluded[t] {
					arrayCaptures = append(arrayCaptures, t)
				}
			}
		}
		cVM, callArgs, cOK := extractVMCall(cBody)
		if len(arrayCaptures) > 0 && cOK && cVM == vmFn {
			cVar = cand
			cArgs = callArgs
			for _, ac := range arrayCaptures {
				aCandidates.add(ac)
			}
		}
	}
	for _, cand := range captured.items {
		aCandidates.add(cand)
	}

	aValues, err := parseSecureChunkValues(source, fPos, aCandidates.items)
	if err != nil {
		return ComixMaterial{}, err
	}

	var funcIdxSlots []int
	if cArgs != nil && len(cArgs) == len(eArgs) {
		for idx := range eArgs {
			ev, eErr := strconv.Atoi(eArgs[idx])
			cv, cErr := strconv.Atoi(cArgs[idx])
			if eErr == nil && cErr == nil && ev != cv {
				funcIdxSlots = append(funcIdxSlots, idx)
			}
		}
	}

	bFuncIndices := make([]int, 0)
	seenBIdx := make(map[int]bool)
	addBIdx := func(v int) {
		if !seenBIdx[v] {
			seenBIdx[v] = true
			bFuncIndices = append(bFuncIndices, v)
		}
	}
	for _, cand := range captured.items {
		if cand == cVar {
			continue
		}
		callRe := regexp.MustCompile(`(?:var |let |const |,)\s*` + regexp.QuoteMeta(cand) + `\s*=\s*\(\(\)=>\s*` + regexp.QuoteMeta(vmFn) + `\(`)
		callLoc := callRe.FindStringIndex(source)
		if callLoc == nil {
			continue
		}
		argsBlock, _, bErr := balancedBlock(source, callLoc[1]-1, '(', ')')
		if bErr != nil {
			continue
		}
		bArgs := splitTopLevelArgs(argsBlock[1 : len(argsBlock)-1])
		if len(funcIdxSlots) > 0 {
			for _, slot := range funcIdxSlots {
				if slot < len(bArgs) {
					if v, pErr := strconv.Atoi(bArgs[slot]); pErr == nil {
						addBIdx(v)
					}
				}
			}
		} else {
			for idx, arg := range bArgs {
				if v, pErr := strconv.Atoi(arg); pErr == nil {
					if idx >= len(eArgs) || arg != eArgs[idx] {
						addBIdx(v)
					}
				}
			}
		}
	}
	if len(bFuncIndices) == 0 {
		return ComixMaterial{}, errors.New("missing Comix chunk definition bytecode index")
	}

	decodeVmm, err := createSecureStringDecoder(source)
	if err != nil {
		return ComixMaterial{}, err
	}
	mcName, mnIndex, err := findSecureMNInit(source)
	if err != nil {
		return ComixMaterial{}, err
	}
	mc, err := parseSecureBytecodeTable(source, mcName, decodeVmm)
	if err != nil {
		return ComixMaterial{}, err
	}
	if mnIndex < 0 || mnIndex >= len(mc) {
		return ComixMaterial{}, errors.New("Comix vm key index out of bounds")
	}
	dtDecode, err := createSecureBase64Decoder(source)
	if err != nil {
		return ComixMaterial{}, err
	}
	xorKey, err := computeSecureXorKey(source, dtDecode, mc[mnIndex])
	if err != nil {
		return ComixMaterial{}, err
	}

	readerSpec, err := parseSecureReaderSpec(source)
	if err != nil {
		return ComixMaterial{}, err
	}
	doTags, err := parseSecureDoTags(source, readerSpec, intConstants)
	if err != nil {
		return ComixMaterial{}, err
	}
	dkLayout, err := parseSecureDkLayout(source, readerSpec, intConstants)
	if err != nil {
		return ComixMaterial{}, err
	}

	for _, funcIdx := range bFuncIndices {
		if funcIdx < 0 || funcIdx >= len(mc) {
			continue
		}
		raw := dtDecode(mc[funcIdx])
		for i := range raw {
			raw[i] ^= xorKey[i%len(xorKey)]
		}
		decoded, ok := decodeBytecodeDefinitions(raw, readerSpec, doTags, dkLayout)
		if !ok {
			continue
		}
		if !poolContainsAllStrings(decoded.pool, comixRequiredDefKeys) {
			continue
		}
		for _, keyXor := range decoded.keyCandidates {
			defs := extractChunkDefinitions(decoded.args, decoded.pool, keyXor)
			if len(defs) == 0 {
				continue
			}
			material, fullCoverage := assembleComixMaterial(defs, aValues)
			if fullCoverage {
				return ComixMaterial{Bytes: material, KeyID: kid}, nil
			}
		}
	}
	return ComixMaterial{}, errors.New("unable to parse Comix secure material")
}

func parseSecureChunkValues(source string, fPos int, candidates []string) (map[string]any, error) {
	prefix := source[:fPos]
	for _, aCand := range candidates {
		escaped := regexp.QuoteMeta(aCand)
		declRe := regexp.MustCompile(`(?:var |let |const |,)` + escaped + `=`)
		assignAtRe := regexp.MustCompile(`^` + escaped + `(?:\.(` + comixJSID + `)|\[["'](` + comixJSID + `)["']])=`)
		firstAssignRe := regexp.MustCompile(`(?:;|,)\s*` + escaped + `(?:\.` + comixJSID + `|\[["']` + comixJSID + `["']])=`)

		for _, declLoc := range declRe.FindAllStringIndex(prefix, -1) {
			windowEnd := declLoc[1] + 600
			if windowEnd > fPos {
				windowEnd = fPos
			}
			if declLoc[1] >= windowEnd {
				continue
			}
			firstRel := firstAssignRe.FindStringIndex(source[declLoc[1]:windowEnd])
			if firstRel == nil {
				continue
			}
			values := make(map[string]any)
			pos := declLoc[1] + firstRel[0]
			for pos < fPos {
				for pos < fPos && (source[pos] == ';' || source[pos] == ',' || isASCIIOrUnicodeSpace(source, pos)) {
					_, sz := utf8.DecodeRuneInString(source[pos:])
					pos += sz
				}
				if pos >= fPos {
					break
				}
				assignLoc := assignAtRe.FindStringSubmatchIndex(source[pos:fPos])
				if assignLoc == nil {
					break
				}
				key := ""
				if assignLoc[2] >= 0 {
					key = source[pos+assignLoc[2] : pos+assignLoc[3]]
				} else if assignLoc[4] >= 0 {
					key = source[pos+assignLoc[4] : pos+assignLoc[5]]
				}
				valPos := pos + assignLoc[1]
				for valPos < fPos && isASCIIOrUnicodeSpace(source, valPos) {
					_, sz := utf8.DecodeRuneInString(source[valPos:])
					valPos += sz
				}
				if valPos >= fPos {
					break
				}
				switch source[valPos] {
				case '[':
					arrText, nextPos, err := balancedBlock(source, valPos, '[', ']')
					if err != nil {
						pos = fPos
						break
					}
					inner := arrText[1 : len(arrText)-1]
					var ints []int
					for _, part := range strings.Split(inner, ",") {
						t := strings.TrimSpace(part)
						if t == "" {
							continue
						}
						v, pErr := strconv.Atoi(t)
						if pErr == nil {
							ints = append(ints, v)
						}
					}
					values[key] = ints
					pos = nextPos
				case '"', '\'':
					text, nextPos, err := readJSString(source, valPos)
					if err != nil {
						pos = fPos
						break
					}
					values[key] = text
					pos = nextPos
				default:
					pos = fPos
				}
			}
			if len(values) > 0 {
				return values, nil
			}
		}
	}
	return nil, errors.New("missing Comix chunk values")
}

func isASCIIOrUnicodeSpace(s string, pos int) bool {
	r, _ := utf8.DecodeRuneInString(s[pos:])
	return unicode.IsSpace(r)
}

func createSecureStringDecoder(source string) (func(int) string, error) {
	var offset int
	var tableFn string
	found := false
	for _, m := range comixSecureVmmGetRe.FindAllStringSubmatch(source, -1) {
		param := m[2]
		if m[3] != param || (m[4] != "" && m[4] != param) || m[7] != param {
			continue
		}
		v, err := strconv.Atoi(m[5])
		if err != nil {
			continue
		}
		offset = v
		tableFn = m[6]
		found = true
		break
	}
	if !found {
		return nil, errors.New("missing Comix secure string getter")
	}
	arrRe := regexp.MustCompile(`function\s+` + regexp.QuoteMeta(tableFn) + `\s*\(\)\s*\{(?:var|let|const)\s+` + comixJSID + `=\[`)
	arrLoc := arrRe.FindStringIndex(source)
	if arrLoc == nil {
		return nil, errors.New("missing Comix secure string table")
	}
	arrayText, arrEnd, err := balancedBlock(source, arrLoc[1]-1, '[', ']')
	if err != nil {
		return nil, err
	}
	words, err := parseJSStringArray(arrayText)
	if err != nil || len(words) == 0 {
		return nil, errors.New("missing Comix secure string table")
	}
	relBreak := strings.Index(source[arrEnd:], ")break")
	if relBreak < 0 {
		return nil, errors.New("missing Comix secure rotation")
	}
	breakPos := arrEnd + relBreak
	ifPos := strings.LastIndex(source[:breakPos], "if(")
	if ifPos < arrEnd {
		return nil, errors.New("missing Comix secure rotation")
	}
	relEq := strings.Index(source[ifPos:breakPos], "===")
	if relEq < 0 {
		return nil, errors.New("missing Comix secure rotation")
	}
	eqPos := ifPos + relEq
	target, err := strconv.ParseFloat(source[ifPos+3:eqPos], 64)
	if err != nil {
		return nil, err
	}
	expression := source[eqPos+3 : breakPos]
	return alignStringRotation(words, offset, target, expression, true, true)
}

func parseJSStringArray(arrayText string) ([]string, error) {
	result := make([]string, 0)
	index := 1
	end := len(arrayText) - 1
	for index < end {
		for index < end && (arrayText[index] == ',' || isASCIIOrUnicodeSpace(arrayText, index)) {
			_, sz := utf8.DecodeRuneInString(arrayText[index:])
			index += sz
		}
		if index >= end {
			break
		}
		if arrayText[index] == '"' || arrayText[index] == '\'' {
			str, next, err := readJSString(arrayText, index)
			if err != nil {
				return nil, err
			}
			result = append(result, str)
			index = next
		} else {
			index++
		}
	}
	return result, nil
}

func findSecureMNInit(source string) (string, int, error) {
	for _, m := range comixSecureMNInitRe.FindAllStringSubmatch(source, -1) {
		if m[4] == m[2] && m[5] == m[3] {
			idx, err := strconv.Atoi(m[3])
			if err != nil {
				return "", 0, err
			}
			return m[2], idx, nil
		}
	}
	return "", 0, errors.New("missing Comix vm key reference")
}

func parseSecureBytecodeTable(source, mcName string, decodeVmm func(int) string) ([]string, error) {
	mcArrRe := regexp.MustCompile(`(?:(?:var|let|const)\s+|,)` + regexp.QuoteMeta(mcName) + `\s*=\s*\[`)
	mcLoc := mcArrRe.FindStringIndex(source)
	if mcLoc == nil {
		return nil, errors.New("missing Comix bytecode table")
	}
	mcText, _, err := balancedBlock(source, mcLoc[1]-1, '[', ']')
	if err != nil {
		return nil, err
	}
	items := make([]string, 0)
	index := 1
	end := len(mcText) - 1
	for index < end {
		for index < end && (mcText[index] == ',' || isASCIIOrUnicodeSpace(mcText, index)) {
			_, sz := utf8.DecodeRuneInString(mcText[index:])
			index += sz
		}
		if index >= end {
			break
		}
		if mcText[index] == '"' || mcText[index] == '\'' {
			str, next, rErr := readJSString(mcText, index)
			if rErr != nil {
				return nil, rErr
			}
			items = append(items, str)
			index = next
		} else {
			relClose := strings.IndexByte(mcText[index:end], ')')
			if relClose < 0 {
				return nil, errors.New("malformed Comix bytecode entry")
			}
			closeParen := index + relClose
			call := mcText[index : closeParen+1]
			argMatch := comixCallArgIntRe.FindStringSubmatch(call)
			if len(argMatch) < 2 {
				return nil, errors.New("missing Comix bytecode table index")
			}
			arg, aErr := strconv.Atoi(argMatch[1])
			if aErr != nil {
				return nil, aErr
			}
			items = append(items, decodeVmm(arg))
			index = closeParen + 1
		}
	}
	return items, nil
}

func createSecureBase64Decoder(source string) (func(string) []byte, error) {
	m := comixSecureCustomB64.FindStringSubmatch(source)
	if len(m) < 2 {
		return nil, errors.New("missing Comix custom base64 alphabet")
	}
	alphabet := m[1]
	var rev [128]int
	for i := range rev {
		rev[i] = -1
	}
	for i := 0; i < len(alphabet); i++ {
		code := alphabet[i]
		if code < 128 {
			rev[code] = i
		}
	}
	return func(str string) []byte {
		pad := 0
		if strings.HasSuffix(str, "==") {
			pad = 2
		} else if strings.HasSuffix(str, "=") {
			pad = 1
		}
		length := ((3 * len(str)) >> 2) - pad
		if length <= 0 {
			return nil
		}
		out := make([]byte, length)
		outIdx := 0
		for i := 0; i+3 < len(str); i += 4 {
			a := rev[str[i]&0x7f]
			b := rev[str[i+1]&0x7f]
			c := rev[str[i+2]&0x7f]
			d := rev[str[i+3]&0x7f]
			out[outIdx] = byte((a << 2) | (b >> 4))
			outIdx++
			if outIdx < length {
				out[outIdx] = byte(((b & 15) << 4) | (c >> 2))
				outIdx++
			}
			if outIdx < length {
				out[outIdx] = byte(((c & 3) << 6) | d)
				outIdx++
			}
		}
		return out
	}, nil
}

func computeSecureXorKey(source string, dtDecode func(string) []byte, mnEncoded string) (string, error) {
	var dfName string
	var dc, c1, c2 uint32
	var sh1, sh2, sh3 uint
	foundDF := false
	for _, m := range comixSecureDFRe.FindAllStringSubmatch(source, -1) {
		v2 := m[2]
		v4 := m[4]
		// 校验所有回指变量一致
		if m[6] != v2 || m[7] != v2 || m[8] != v2 || m[12] != v2 ||
			m[14] != v2 || m[15] != v2 || m[16] != v2 || m[22] != v2 ||
			m[24] != v2 || m[25] != v2 {
			continue
		}
		if (m[10] != "" && m[10] != v4) || (m[11] != "" && m[11] != v4) || m[13] != v4 ||
			(m[18] != "" && m[18] != v4) || (m[20] != "" && m[20] != v4) || m[23] != v4 {
			continue
		}
		dc64, _ := strconv.ParseUint(m[3], 10, 64)
		c164, _ := strconv.ParseUint(m[5], 10, 64)
		s1, _ := strconv.Atoi(m[9])
		s2, _ := strconv.Atoi(m[17])
		c2Raw := m[19]
		if c2Raw == "" {
			c2Raw = m[21]
		}
		c264, _ := strconv.ParseUint(c2Raw, 10, 64)
		s3, _ := strconv.Atoi(m[26])

		dfName = m[1]
		dc = uint32(dc64)
		c1 = uint32(c164)
		c2 = uint32(c264)
		sh1 = uint(s1)
		sh2 = uint(s2)
		sh3 = uint(s3)
		foundDF = true
		break
	}
	if !foundDF {
		return "", errors.New("missing Comix seed helper")
	}

	dc = (dc ^ (dc >> sh1)) * c1
	dc = (dc ^ (dc >> sh2)) * c2
	dc = dc ^ (dc >> sh3)
	dy := fmt.Sprintf("%08x", dc)

	// NOTE: 混淆器会随机重排函数声明顺序，navigator 探测片段不一定紧邻 seed 函数，优先按 seed 调用点定位再回落全文件。
	dfHexCallRe := regexp.MustCompile(`(?:"00000000"|'00000000')\+` + regexp.QuoteMeta(dfName) + `\(\)\.toString\(16\)\)\.slice\(-8\)`)
	navProp := ""
	for _, callLoc := range dfHexCallRe.FindAllStringIndex(source, -1) {
		end := callLoc[1] + 500
		if end > len(source) {
			end = len(source)
		}
		if nm := comixSecureNavPropRe.FindStringSubmatch(source[callLoc[1]:end]); len(nm) >= 2 {
			navProp = nm[1]
			break
		}
	}
	if navProp == "" {
		if nm := comixSecureNavPropRe.FindStringSubmatch(source); len(nm) >= 2 {
			navProp = nm[1]
		}
	}
	da := ""
	switch navProp {
	case "appCodeName":
		da = "Mozilla"
	case "product":
		da = "Gecko"
	case "appName":
		da = "Netscape"
	}
	dlStr := dy + da

	vmmxLoc := comixSecureVmmxAssignRe.FindStringIndex(source)
	if vmmxLoc == nil {
		return "", errors.New("missing Comix vmmx assignment")
	}
	blockStart := vmmxLoc[0] - 600
	if blockStart < 0 {
		blockStart = 0
	}
	vmmxBlock := source[blockStart:vmmxLoc[1]]
	roundsMatch := comixSecureVmmxRoundsRe.FindStringSubmatch(vmmxBlock)
	if len(roundsMatch) < 3 {
		return "", errors.New("missing Comix vmmx rounds")
	}
	baseRounds, err := strconv.Atoi(roundsMatch[1])
	if err != nil {
		return "", err
	}
	modRounds64, err := strconv.ParseUint(roundsMatch[2], 10, 32)
	if err != nil || modRounds64 == 0 {
		return "", errors.New("invalid Comix vmmx mod rounds")
	}
	var op1, op2, op3 string
	var s1, s2, s3 uint
	foundShift := false
	for _, sm := range comixSecureVmmxShiftsRe.FindAllStringSubmatch(vmmxBlock, -1) {
		v := sm[1]
		if sm[2] != v || sm[5] != v || sm[6] != v || sm[9] != v || sm[10] != v {
			continue
		}
		v1, _ := strconv.Atoi(sm[4])
		v2, _ := strconv.Atoi(sm[8])
		v3, _ := strconv.Atoi(sm[12])
		op1, s1 = sm[3], uint(v1)
		op2, s2 = sm[7], uint(v2)
		op3, s3 = sm[11], uint(v3)
		foundShift = true
		break
	}
	if !foundShift {
		return "", errors.New("missing Comix vmmx shifts")
	}

	mnBytes := dtDecode(mnEncoded)
	dlBytes := make([]byte, len(mnBytes))
	for i, b := range mnBytes {
		dlBytes[i] = b ^ dy[i%len(dy)]
	}
	t0 := u32le(dlBytes, 0)
	rounds := baseRounds + int(u32le(dlBytes, 4)%uint32(modRounds64))
	for i := 0; i < rounds; i++ {
		t0 = applyShift32(t0, op1, s1)
		t0 = applyShift32(t0, op2, s2)
		t0 = applyShift32(t0, op3, s3)
	}
	vmmx := fmt.Sprintf("%08x", t0)
	return dlStr + vmmx, nil
}

type secureReaderSpec struct {
	mU8     string
	mU16    string
	mI32    string
	mU32    string
	mF64    string
	mVar    string
	mStr    string
	mXorStr string
	strMul  uint32
	sxOp1   string
	sx1     uint
	sxOp2   string
	sx2     uint
	sxOp3   string
	sx3     uint
}

func parseSecureReaderSpec(source string) (secureReaderSpec, error) {
	dzMatch := comixSecureDZCtorRe.FindStringSubmatch(source)
	if len(dzMatch) < 2 {
		return secureReaderSpec{}, errors.New("missing Comix reader class")
	}
	dzName := dzMatch[1]
	protoRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(dzName) + `\.prototype\.(` + comixJSID + `)\s*=\s*function\s*\([^)]*\)\s*\{`)
	type methodEntry struct {
		name string
		body string
	}
	var methods []methodEntry
	for _, loc := range protoRe.FindAllStringSubmatchIndex(source, -1) {
		name := source[loc[2]:loc[3]]
		body, _, err := balancedBlock(source, loc[1]-1, '{', '}')
		if err != nil {
			continue
		}
		methods = append(methods, methodEntry{name: name, body: body})
	}

	findMethod := func(pred func(string) bool) (methodEntry, bool) {
		for _, m := range methods {
			if pred(m.body) {
				return m, true
			}
		}
		return methodEntry{}, false
	}

	mU8, ok := findMethod(func(b string) bool { return comixReaderU8Re.MatchString(b) })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader u8")
	}
	mU16, ok := findMethod(func(b string) bool { return comixReaderU16Re.MatchString(b) })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader u16")
	}
	mI32, ok := findMethod(func(b string) bool { return comixReaderI32Re.MatchString(b) })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader i32")
	}
	mU32, ok := findMethod(func(b string) bool { return comixReaderU32Re.MatchString(b) })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader u32")
	}
	mF64, ok := findMethod(func(b string) bool { return strings.Contains(b, "4503599627370496") })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader f64")
	}
	mVar, ok := findMethod(func(b string) bool { return comixReaderVarRe.MatchString(b) })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader varint")
	}
	mStr, ok := findMethod(func(b string) bool { return comixReaderStrRe.MatchString(b) && !strings.Contains(b, ">>>0||1") })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader str")
	}
	mXor, ok := findMethod(func(b string) bool { return comixReaderXorMulRe.MatchString(b) })
	if !ok {
		return secureReaderSpec{}, errors.New("missing Comix reader xorStr")
	}
	mulMatch := comixReaderXorMulRe.FindStringSubmatch(mXor.body)
	mulRaw := mulMatch[1]
	if mulRaw == "" {
		mulRaw = mulMatch[2]
	}
	strMul64, err := strconv.ParseUint(mulRaw, 10, 64)
	if err != nil {
		return secureReaderSpec{}, err
	}

	var sxOp1, sxOp2, sxOp3 string
	var sx1, sx2, sx3 uint
	foundXorShift := false
	for _, sm := range comixSecureXorShiftsRe.FindAllStringSubmatch(mXor.body, -1) {
		v := sm[1]
		if sm[2] != v || sm[5] != v || sm[8] != v {
			continue
		}
		v1, _ := strconv.Atoi(sm[4])
		v2, _ := strconv.Atoi(sm[7])
		v3, _ := strconv.Atoi(sm[10])
		sxOp1, sx1 = sm[3], uint(v1)
		sxOp2, sx2 = sm[6], uint(v2)
		sxOp3, sx3 = sm[9], uint(v3)
		foundXorShift = true
		break
	}
	if !foundXorShift {
		return secureReaderSpec{}, errors.New("missing Comix reader xor shifts")
	}

	return secureReaderSpec{
		mU8:     mU8.name,
		mU16:    mU16.name,
		mI32:    mI32.name,
		mU32:    mU32.name,
		mF64:    mF64.name,
		mVar:    mVar.name,
		mStr:    mStr.name,
		mXorStr: mXor.name,
		strMul:  uint32(strMul64),
		sxOp1:   sxOp1,
		sx1:     sx1,
		sxOp2:   sxOp2,
		sx2:     sx2,
		sxOp3:   sxOp3,
		sx3:     sx3,
	}, nil
}

type comixDoTag int

const (
	doTagNull comixDoTag = iota
	doTagUndef
	doTagFalse
	doTagTrue
	doTagI8
	doTagI16
	doTagI32
	doTagF64
	doTagString
	doTagBigInt
	doTagRegex
	doTagSubFunc
)

func parseSecureDoTags(source string, spec secureReaderSpec, intConstants map[string]int64) (map[int]comixDoTag, error) {
	doRe := regexp.MustCompile(`function\s+` + comixJSID + `\s*\(` + comixJSID + `,` + comixJSID + `,` + comixJSID + `\)\s*\{\s*switch\(` + comixJSID + `\.` + regexp.QuoteMeta(spec.mU8) + `\(\)\)\s*\{`)
	doLoc := doRe.FindStringIndex(source)
	if doLoc == nil {
		return nil, errors.New("missing Comix constant decoder")
	}
	switchBody, _, err := balancedBlock(source, doLoc[1]-1, '{', '}')
	if err != nil {
		return nil, err
	}
	cases := comixCaseLabelRe.FindAllStringSubmatchIndex(switchBody, -1)
	tags := make(map[int]comixDoTag, len(cases))
	for i, cLoc := range cases {
		tok := switchBody[cLoc[2]:cLoc[3]]
		tagVal, ok := resolveIntToken(tok, intConstants)
		if !ok {
			return nil, fmt.Errorf("unresolved Comix constant tag: %s", tok)
		}
		start := cLoc[1]
		end := len(switchBody) - 1
		if i+1 < len(cases) {
			end = cases[i+1][0]
		}
		rawBody := switchBody[start:end]
		body := rawBody
		if !strings.HasPrefix(strings.TrimLeftFunc(rawBody, unicode.IsSpace), "default:") {
			if idx := strings.Index(rawBody, "default:"); idx >= 0 {
				body = rawBody[:idx]
			}
		}
		switch {
		case comixReturnNullRe.MatchString(body):
			tags[tagVal] = doTagNull
		case strings.Contains(body, "return!1"):
			tags[tagVal] = doTagFalse
		case strings.Contains(body, "return!0"):
			tags[tagVal] = doTagTrue
		case strings.Contains(body, "BigInt("):
			tags[tagVal] = doTagBigInt
		case strings.Contains(body, spec.mXorStr):
			tags[tagVal] = doTagString
		case strings.Contains(body, "RegExp("):
			tags[tagVal] = doTagRegex
		case strings.Contains(body, "127?"):
			tags[tagVal] = doTagI8
		case strings.Contains(body, "32767?"):
			tags[tagVal] = doTagI16
		case strings.Contains(body, spec.mI32):
			tags[tagVal] = doTagI32
		case strings.Contains(body, spec.mF64):
			tags[tagVal] = doTagF64
		case strings.Contains(body, "length"):
			tags[tagVal] = doTagSubFunc
		default:
			tags[tagVal] = doTagUndef
		}
	}
	return tags, nil
}

type headerReadOp struct {
	pos    int
	bit    uint32
	isMap  bool
	lhs    string
	method string
}

type t9ReadOp int

const (
	t9SkipLeb7 t9ReadOp = iota
	t9T6
	t9T7
)

type insnOrder int

const (
	insnT6ThenT7 insnOrder = iota
	insnT7ThenT6
	insnT6T7
	insnT7T6
)

type secureDkLayout struct {
	duXor     uint32
	deVar     string
	t5Key     string
	headerOps []headerReadOp
	t9Bit     uint32
	t9Order   []t9ReadOp
	cDl       int32
	cDx       int32
	cT8       int32
	cT4       int32
	branches  map[int]insnOrder
}

func parseSecureDkLayout(source string, spec secureReaderSpec, intConstants map[string]int64) (secureDkLayout, error) {
	dkRe := regexp.MustCompile(`function\s+` + comixJSID + `\s*\(` + comixJSID + `,` + comixJSID + `\)\s*\{(?:let|var)\s+(` + comixJSID + `);if\([^)]*\)(` + comixJSID + `)=` + comixJSID + `;else\{`)
	var readerVar string
	dkStartPos := -1
	for _, loc := range dkRe.FindAllStringSubmatchIndex(source, -1) {
		v1 := source[loc[2]:loc[3]]
		v2 := source[loc[4]:loc[5]]
		if v1 == v2 {
			readerVar = v1
			dkStartPos = loc[0]
			break
		}
	}
	if dkStartPos < 0 {
		return secureDkLayout{}, errors.New("missing Comix bytecode parser")
	}
	braceRel := strings.IndexByte(source[dkStartPos:], '{')
	if braceRel < 0 {
		return secureDkLayout{}, errors.New("missing Comix bytecode parser brace")
	}
	dkBody, _, err := balancedBlock(source, dkStartPos+braceRel, '{', '}')
	if err != nil {
		return secureDkLayout{}, err
	}

	escReader := regexp.QuoteMeta(readerVar)
	duRe := regexp.MustCompile(
		`(?:let|var)\s+(` + comixJSID + `)=(?:(\d+)\^` + escReader + `\.` + regexp.QuoteMeta(spec.mU32) + `\(\)|` + escReader + `\.` + regexp.QuoteMeta(spec.mU32) + `\(\)\^(\d+))` +
			`,(` + comixJSID + `)=` + escReader + `\.` + regexp.QuoteMeta(spec.mVar) + `\(\)` +
			`,(` + comixJSID + `)=` + escReader + `\.` + regexp.QuoteMeta(spec.mVar) + `\(\)`,
	)
	duMatch := duRe.FindStringSubmatch(dkBody)
	if len(duMatch) < 6 {
		return secureDkLayout{}, errors.New("missing Comix header flags")
	}
	duVar := duMatch[1]
	duXorRaw := duMatch[2]
	if duXorRaw == "" {
		duXorRaw = duMatch[3]
	}
	duXor64, err := strconv.ParseUint(duXorRaw, 10, 64)
	if err != nil {
		return secureDkLayout{}, err
	}
	dlVar := duMatch[4]
	dxVar := duMatch[5]

	deRe := regexp.MustCompile(`(` + comixJSID + `)=\{"__proto__":null,(?:"[012]":(?:0|void 0),?){3}\}`)
	deMatch := deRe.FindStringSubmatch(dkBody)
	if len(deMatch) < 2 {
		return secureDkLayout{}, errors.New("missing Comix header state")
	}
	deVar := deMatch[1]

	t4T5Re := regexp.MustCompile(`(?:let|var)\s+(` + comixJSID + `)=` + escReader + `\.` + regexp.QuoteMeta(spec.mVar) + `\(\),` + comixJSID + `=(` + comixJSID + `\[[^\]]+])\|\|0`)
	t4T5Match := t4T5Re.FindStringSubmatch(dkBody)
	if len(t4T5Match) < 3 {
		return secureDkLayout{}, errors.New("missing Comix string seed slot")
	}
	t4Var := t4T5Match[1]
	t5Key := canonicalSlotKey(t4T5Match[2])

	hdrStart := strings.Index(dkBody, deVar+"=")
	if hdrStart < 0 {
		return secureDkLayout{}, errors.New("missing Comix header section")
	}
	hdrEndRel := strings.Index(dkBody[hdrStart:], "Invalid array length")
	if hdrEndRel < 0 {
		return secureDkLayout{}, errors.New("missing Comix header end")
	}
	hdrSrc := dkBody[hdrStart : hdrStart+hdrEndRel]

	escDu := regexp.QuoteMeta(duVar)
	bitCheck := `(?:(` + comixIntOrID + `)&` + escDu + `|` + escDu + `&(` + comixIntOrID + `))`

	var ops []headerReadOp
	mapOpRe := regexp.MustCompile(bitCheck + `\)\{(?:let|var)\s+` + comixJSID + `=` + escReader + `\.` + regexp.QuoteMeta(spec.mVar) + `\(\)`)
	for _, loc := range mapOpRe.FindAllStringSubmatchIndex(hdrSrc, -1) {
		rawBit := submatchAt(hdrSrc, loc, 1)
		if rawBit == "" {
			rawBit = submatchAt(hdrSrc, loc, 2)
		}
		bit, ok := resolveIntToken(rawBit, intConstants)
		if !ok {
			return secureDkLayout{}, fmt.Errorf("unresolved Comix header map bit: %s", rawBit)
		}
		ops = append(ops, headerReadOp{pos: loc[0], bit: uint32(bit), isMap: true})
	}
	fieldOpRe := regexp.MustCompile(bitCheck + `&&\(([^=]+)=` + escReader + `\.(` + comixJSID + `)\(\)\)`)
	for _, loc := range fieldOpRe.FindAllStringSubmatchIndex(hdrSrc, -1) {
		rawBit := submatchAt(hdrSrc, loc, 1)
		if rawBit == "" {
			rawBit = submatchAt(hdrSrc, loc, 2)
		}
		bit, ok := resolveIntToken(rawBit, intConstants)
		if !ok {
			return secureDkLayout{}, fmt.Errorf("unresolved Comix header field bit: %s", rawBit)
		}
		ops = append(ops, headerReadOp{
			pos:    loc[0],
			bit:    uint32(bit),
			isMap:  false,
			lhs:    submatchAt(hdrSrc, loc, 3),
			method: submatchAt(hdrSrc, loc, 4),
		})
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].pos < ops[j].pos })

	t8T9Re := regexp.MustCompile(`(?:let|var)\s+(` + comixJSID + `)=` + escReader + `\.` + regexp.QuoteMeta(spec.mVar) + `\(\),(` + comixJSID + `)=!!\(` + bitCheck + `\)`)
	t8T9Match := t8T9Re.FindStringSubmatch(dkBody)
	if len(t8T9Match) < 5 {
		return secureDkLayout{}, errors.New("missing Comix instruction mode flag")
	}
	t8Var := t8T9Match[1]
	t9Var := t8T9Match[2]
	t9RawBit := t8T9Match[3]
	if t9RawBit == "" {
		t9RawBit = t8T9Match[4]
	}
	t9Bit, ok := resolveIntToken(t9RawBit, intConstants)
	if !ok {
		return secureDkLayout{}, fmt.Errorf("unresolved Comix instruction mode bit: %s", t9RawBit)
	}

	t6Re := regexp.MustCompile(`function\s+(` + comixJSID + `)\(` + comixJSID + `\)\{return ` + comixJSID + `\.` + regexp.QuoteMeta(spec.mVar) + `\(1\)-1\|0\}`)
	t6Match := t6Re.FindStringSubmatch(dkBody)
	if len(t6Match) < 2 {
		return secureDkLayout{}, errors.New("missing Comix operand reader")
	}
	t6Name := t6Match[1]

	t7Re := regexp.MustCompile(`function\s+(` + comixJSID + `)\(` + comixJSID + `\)\{(?:let|var)\s+` + comixJSID + `=` + comixJSID + `\.` + regexp.QuoteMeta(spec.mU8) + `\(\);return ` + comixJSID + `<248`)
	t7Match := t7Re.FindStringSubmatch(dkBody)
	if len(t7Match) < 2 {
		return secureDkLayout{}, errors.New("missing Comix opcode reader")
	}
	t7Name := t7Match[1]

	t9IfRe := regexp.MustCompile(`if\(` + regexp.QuoteMeta(t9Var) + `\)\{`)
	t9IfLoc := t9IfRe.FindStringIndex(dkBody)
	if t9IfLoc == nil {
		return secureDkLayout{}, errors.New("missing Comix compact instruction branch")
	}
	t9IfBody, _, err := balancedBlock(dkBody, t9IfLoc[1]-1, '{', '}')
	if err != nil {
		return secureDkLayout{}, err
	}
	t9ForPos := strings.Index(t9IfBody, "for(")
	if t9ForPos < 0 {
		return secureDkLayout{}, errors.New("missing Comix compact instruction loop")
	}
	t9ForBraceRel := strings.IndexByte(t9IfBody[t9ForPos:], '{')
	if t9ForBraceRel < 0 {
		return secureDkLayout{}, errors.New("missing Comix compact instruction loop body")
	}
	t9LoopBody, _, err := balancedBlock(t9IfBody, t9ForPos+t9ForBraceRel, '{', '}')
	if err != nil {
		return secureDkLayout{}, err
	}
	type t9Pos struct {
		op  t9ReadOp
		pos int
	}
	t9Pairs := []t9Pos{
		{t9SkipLeb7, strings.Index(t9LoopBody, ">=128")},
		{t9T6, strings.Index(t9LoopBody, t6Name+"(")},
		{t9T7, strings.Index(t9LoopBody, t7Name+"(")},
	}
	for _, p := range t9Pairs {
		if p.pos < 0 {
			return secureDkLayout{}, errors.New("missing Comix compact instruction reader op")
		}
	}
	sort.Slice(t9Pairs, func(i, j int) bool { return t9Pairs[i].pos < t9Pairs[j].pos })
	t9Order := []t9ReadOp{t9Pairs[0].op, t9Pairs[1].op, t9Pairs[2].op}

	swRe := regexp.MustCompile(`switch\(\(([^)]+)\)>>>0&3\)\{`)
	swLoc := swRe.FindStringSubmatchIndex(dkBody)
	if swLoc == nil {
		return secureDkLayout{}, errors.New("missing Comix instruction order switch")
	}
	swExpr := dkBody[swLoc[2]:swLoc[3]]
	coeffs := make(map[string]int32)
	for _, m := range comixSwitchTermRe.FindAllStringSubmatch(swExpr, -1) {
		if m[1] != "" {
			v, _ := strconv.ParseInt(m[1], 10, 64)
			coeffs[m[2]] = int32(v)
		} else {
			v, _ := strconv.ParseInt(m[4], 10, 64)
			coeffs[m[3]] = int32(v)
		}
	}
	cDl, ok1 := coeffs[dlVar]
	cDx, ok2 := coeffs[dxVar]
	cT8, ok3 := coeffs[t8Var]
	cT4, ok4 := coeffs[t4Var]
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return secureDkLayout{}, errors.New("missing Comix switch coeff")
	}

	swBody, _, err := balancedBlock(dkBody, swLoc[1]-1, '{', '}')
	if err != nil {
		return secureDkLayout{}, err
	}
	branches := make(map[int]insnOrder)
	branchLocs := comixBranchLabelRe.FindAllStringSubmatchIndex(swBody, -1)
	for i, loc := range branchLocs {
		key := -1
		if kStr := submatchAt(swBody, loc, 1); kStr != "" {
			if k, pErr := strconv.Atoi(kStr); pErr == nil {
				key = k
			}
		}
		start := loc[1]
		end := len(swBody) - 1
		if i+1 < len(branchLocs) {
			end = branchLocs[i+1][0]
		}
		body := swBody[start:end]
		loops := len(comixForLoopRe.FindAllStringIndex(body, -1))
		t6Pos := strings.Index(body, t6Name+"(")
		t7Pos := strings.Index(body, t7Name+"(")
		if loops == 2 {
			if t6Pos < t7Pos {
				branches[key] = insnT6ThenT7
			} else {
				branches[key] = insnT7ThenT6
			}
		} else {
			if t6Pos < t7Pos {
				branches[key] = insnT6T7
			} else {
				branches[key] = insnT7T6
			}
		}
	}

	return secureDkLayout{
		duXor:     uint32(duXor64),
		deVar:     deVar,
		t5Key:     t5Key,
		headerOps: ops,
		t9Bit:     uint32(t9Bit),
		t9Order:   t9Order,
		cDl:       cDl,
		cDx:       cDx,
		cT8:       cT8,
		cT4:       cT4,
		branches:  branches,
	}, nil
}

type decodedVMFunction struct {
	pool          []any
	args          []int
	keyCandidates []int
}

func decodeBytecodeDefinitions(
	raw []byte,
	spec secureReaderSpec,
	doTags map[int]comixDoTag,
	layout secureDkLayout,
) (decodedVMFunction, bool) {
	reader := &comixByteReader{bytes: raw}
	if !reader.hasRemaining() {
		return decodedVMFunction{}, false
	}
	reader.u8()
	du := layout.duXor ^ reader.u32()
	dl := reader.varInt(false)
	dx := reader.varInt(false)
	de1, de2, t5 := 0, 0, 0
	for _, op := range layout.headerOps {
		if (du & op.bit) == 0 {
			continue
		}
		if op.isMap {
			count := reader.varInt(false)
			for i := 0; i < count; i++ {
				reader.varInt(false)
				reader.varInt(false)
			}
		} else {
			var val int
			if op.method == spec.mVar {
				val = reader.varInt(false)
			} else {
				val = int(int32(reader.u32()))
			}
			compactLhs := comixWhitespaceRe.ReplaceAllString(op.lhs, "")
			switch {
			case compactLhs == layout.deVar+"[1]":
				de1 = val
			case compactLhs == layout.deVar+"[2]":
				de2 = val
			case canonicalSlotKey(op.lhs) == layout.t5Key:
				t5 = val
			}
		}
	}
	t4 := reader.varInt(false)
	if reader.failed || t4 < 0 || t4 > comixMaxPoolSize {
		return decodedVMFunction{}, false
	}
	pool := make([]any, 0, t4)
	for i := 0; i < t4; i++ {
		tag, ok := doTags[reader.u8()]
		if !ok || reader.failed {
			return decodedVMFunction{}, false
		}
		switch tag {
		case doTagNull, doTagUndef:
			pool = append(pool, nil)
		case doTagFalse:
			pool = append(pool, false)
		case doTagTrue:
			pool = append(pool, true)
		case doTagI8:
			pool = append(pool, reader.i8())
		case doTagI16:
			pool = append(pool, reader.i16())
		case doTagI32:
			pool = append(pool, reader.i32())
		case doTagF64:
			pool = append(pool, reader.f64())
		case doTagString:
			if t5 != 0 {
				pool = append(pool, reader.xorString(i, int32(t5), spec))
			} else {
				pool = append(pool, reader.plainString())
			}
		case doTagBigInt:
			pool = append(pool, reader.plainString())
		case doTagRegex:
			reader.plainString()
			reader.plainString()
			pool = append(pool, nil)
		case doTagSubFunc:
			length := reader.varInt(false)
			reader.skip(length)
			pool = append(pool, nil)
		}
		if reader.failed {
			return decodedVMFunction{}, false
		}
	}
	t8 := reader.varInt(false)
	if reader.failed || t8 < 0 || t8 > comixMaxInsnCount {
		return decodedVMFunction{}, false
	}
	args := make([]int, t8)
	if (du & layout.t9Bit) != 0 {
		for i := 0; i < t8; i++ {
			for _, step := range layout.t9Order {
				switch step {
				case t9SkipLeb7:
					reader.skipLeb7()
				case t9T6:
					args[i] = reader.t6()
				case t9T7:
					reader.t7()
				}
			}
		}
	} else {
		selector := int(((layout.cDl * int32(dl)) ^ (layout.cDx * int32(dx)) ^ (layout.cT8 * int32(t8)) ^ (layout.cT4 * int32(t4))) & 3)
		order, ok := layout.branches[selector]
		if !ok {
			order, ok = layout.branches[-1]
			if !ok {
				return decodedVMFunction{}, false
			}
		}
		switch order {
		case insnT6ThenT7:
			for i := 0; i < t8; i++ {
				args[i] = reader.t6()
			}
			for i := 0; i < t8; i++ {
				reader.t7()
			}
		case insnT7ThenT6:
			for i := 0; i < t8; i++ {
				reader.t7()
			}
			for i := 0; i < t8; i++ {
				args[i] = reader.t6()
			}
		case insnT6T7:
			for i := 0; i < t8; i++ {
				args[i] = reader.t6()
				reader.t7()
			}
		case insnT7T6:
			for i := 0; i < t8; i++ {
				reader.t7()
				args[i] = reader.t6()
			}
		}
	}
	if reader.failed {
		return decodedVMFunction{}, false
	}
	candidates := distinctInts(de1, de2, 0)
	return decodedVMFunction{pool: pool, args: args, keyCandidates: candidates}, true
}

func distinctInts(vals ...int) []int {
	out := make([]int, 0, len(vals))
	for _, v := range vals {
		dup := false
		for _, e := range out {
			if e == v {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, v)
		}
	}
	return out
}

func poolContainsAllStrings(pool []any, keys []string) bool {
	present := make(map[string]bool, len(keys))
	for _, item := range pool {
		if s, ok := item.(string); ok {
			present[s] = true
		}
	}
	for _, k := range keys {
		if !present[k] {
			return false
		}
	}
	return true
}

type comixChunkDef struct {
	id    string
	start int
	mask  int
	enc   int
}

func extractChunkDefinitions(args []int, pool []any, keyXor int) []comixChunkDef {
	var result []comixChunkDef
	var id string
	var hasID bool
	var start, mask, enc int
	var hasStart, hasMask, hasEnc bool
	var prev any

	for _, arg := range args {
		idx := -1
		if arg >= 0 {
			idx = arg ^ keyXor
		}
		var value any
		if idx >= 0 && idx < len(pool) {
			value = pool[idx]
		}
		if s, ok := value.(string); ok {
			switch s {
			case "id":
				if ps, ok2 := prev.(string); ok2 {
					id, hasID = ps, true
				} else {
					id, hasID = "", false
				}
			case "start":
				start, hasStart = anyToInt(prev)
			case "mask":
				mask, hasMask = anyToInt(prev)
			case "enc":
				enc, hasEnc = anyToInt(prev)
			default:
				prev = value
			}
		} else if value != nil {
			prev = value
		}
		if hasID && hasStart && hasMask && hasEnc {
			result = append(result, comixChunkDef{id: id, start: start, mask: mask, enc: enc})
			hasID, hasStart, hasMask, hasEnc = false, false, false, false
		}
	}
	return result
}

func anyToInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func assembleComixMaterial(definitions []comixChunkDef, values map[string]any) ([]byte, bool) {
	material := make([]byte, comixMaterialSize)
	written := make([]bool, comixMaterialSize)
	for _, def := range definitions {
		src, ok := values[def.id]
		if !ok {
			return material, false
		}
		var decoded []int
		switch def.enc {
		case 1:
			s, ok2 := src.(string)
			if !ok2 {
				return material, false
			}
			for _, r := range s {
				decoded = append(decoded, int(r)-33)
			}
		case 2:
			switch v := src.(type) {
			case []int:
				if len(v) > 1 {
					decoded = append(decoded, v[1:]...)
				}
			case string:
				runes := []rune(v)
				if len(runes) > 1 {
					for _, r := range runes[1:] {
						decoded = append(decoded, int(r))
					}
				}
			default:
				return material, false
			}
		default:
			switch v := src.(type) {
			case []int:
				decoded = append(decoded, v...)
			case string:
				for _, r := range v {
					decoded = append(decoded, int(r))
				}
			default:
				return material, false
			}
		}
		if def.start < 0 || def.start+len(decoded) > comixMaterialSize {
			return material, false
		}
		for i, val := range decoded {
			pos := def.start + i
			material[pos] = byte(val ^ def.mask)
			written[pos] = true
		}
	}
	for _, w := range written {
		if !w {
			return material, false
		}
	}
	return material, true
}

func createLegacyDecoder(source string) (func(int) string, error) {
	prelude := comixPreludeRe.FindStringSubmatch(source)
	if len(prelude) < 3 {
		return nil, errors.New("missing Comix decoder prelude")
	}
	decoderName := prelude[1]
	tableName := prelude[2]
	arrayRe := regexp.MustCompile(`function ` + regexp.QuoteMeta(tableName) + `\(\)\{const \w+=\[`)
	arrayLoc := arrayRe.FindStringIndex(source)
	if arrayLoc == nil {
		return nil, errors.New("missing Comix string table")
	}
	arrayText, _, err := balancedBlock(source, arrayLoc[1]-1, '[', ']')
	if err != nil {
		return nil, err
	}
	var words []string
	if err := json.Unmarshal([]byte(arrayText), &words); err != nil {
		words, err = parseJSStringArray(arrayText)
		if err != nil {
			return nil, err
		}
	}
	if len(words) == 0 {
		return nil, errors.New("missing Comix string table")
	}
	prefix := source
	if idx := strings.Index(source, "import{"); idx >= 0 {
		prefix = source[:idx]
	}
	rotMatch := comixRotationRe.FindStringSubmatch(prefix)
	if len(rotMatch) < 3 {
		return nil, errors.New("missing Comix rotation")
	}
	target, err := strconv.ParseFloat(rotMatch[1], 64)
	if err != nil {
		return nil, err
	}
	expression := rotMatch[2]
	offsetRe := regexp.MustCompile(`function ` + regexp.QuoteMeta(decoderName) + `\([^)]*\)\{[^}]*?-=(\d+)`)
	offsetMatch := offsetRe.FindStringSubmatch(source)
	if len(offsetMatch) < 2 {
		return nil, errors.New("missing Comix decoder offset")
	}
	offset, err := strconv.Atoi(offsetMatch[1])
	if err != nil {
		return nil, err
	}
	return alignStringRotation(words, offset, target, expression, false, false)
}

func alignStringRotation(
	words []string,
	offset int,
	target float64,
	expression string,
	rawStrings bool,
	anchorLeading bool,
) (func(int) string, error) {
	n := len(words)
	for shift := 0; shift < n; shift++ {
		s := shift
		decode := func(index int) string {
			idx := index - offset
			if idx < 0 || idx >= n {
				return ""
			}
			raw := words[(idx+s)%n]
			if rawStrings {
				return raw
			}
			if raw == "" {
				return ""
			}
			return decodeLegacyString(raw)
		}
		expr := &comixExpr{text: expression, decode: decode, anchorLeading: anchorLeading}
		val, err := expr.evaluate()
		if err == nil && !math.IsNaN(val) && math.Abs(val-target) < 0.000001 {
			return decode, nil
		}
	}
	return nil, errors.New("unable to align Comix string table")
}

func parseLegacyValues(source string, decode func(int) string, valueTable string) (map[string]any, error) {
	values := make(map[string]any)
	assignRe := regexp.MustCompile(regexp.QuoteMeta(valueTable) + `\[\w+\((\d+)\)]=(?:\[([^]]*)]|\w+\((\d+)\))`)
	for _, m := range assignRe.FindAllStringSubmatch(source, -1) {
		kIdx, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, err
		}
		id := decode(kIdx)
		if m[2] != "" {
			parts := strings.Split(m[2], ",")
			ints := make([]int, 0, len(parts))
			for _, p := range parts {
				v, pErr := strconv.Atoi(strings.TrimSpace(p))
				if pErr != nil {
					return nil, pErr
				}
				ints = append(ints, v)
			}
			values[id] = ints
		} else {
			vIdx, err := strconv.Atoi(m[3])
			if err != nil {
				return nil, err
			}
			values[id] = decode(vIdx)
		}
	}
	return values, nil
}

func parseLegacyDefinitions(source string, decode func(int) string, chunkNames string) ([]comixChunkDef, error) {
	defs := make(map[string]map[string]string)
	for _, m := range comixPropAssignRe.FindAllStringSubmatch(source, -1) {
		variable := m[1]
		propIdx, _ := strconv.Atoi(m[2])
		prop := decode(propIdx)
		if defs[variable] == nil {
			defs[variable] = make(map[string]string)
		}
		defs[variable][prop] = m[3]
	}
	for _, m := range comixIDAssignRe.FindAllStringSubmatch(source, -1) {
		variable := m[1]
		idIdx, _ := strconv.Atoi(m[2])
		if defs[variable] == nil {
			defs[variable] = make(map[string]string)
		}
		defs[variable]["id"] = decode(idIdx)
	}
	names := strings.Split(chunkNames, ",")
	result := make([]comixChunkDef, 0, len(names))
	for _, rawName := range names {
		name := strings.TrimSpace(rawName)
		mp, ok := defs[name]
		if !ok {
			return nil, fmt.Errorf("missing Comix chunk definition: %s", name)
		}
		start, err1 := strconv.Atoi(mp["start"])
		mask, err2 := strconv.Atoi(mp["mask"])
		enc, err3 := strconv.Atoi(mp["enc"])
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, fmt.Errorf("malformed Comix chunk definition: %s", name)
		}
		result = append(result, comixChunkDef{
			id:    mp["id"],
			start: start,
			mask:  mask,
			enc:   enc,
		})
	}
	return result, nil
}

func readJSString(source string, start int) (string, int, error) {
	if start >= len(source) {
		return "", start, errors.New("unterminated Comix JS string")
	}
	quote := source[start]
	var sb strings.Builder
	index := start + 1
	for index < len(source) {
		ch := source[index]
		if ch == quote {
			return sb.String(), index + 1, nil
		}
		if ch != '\\' {
			if ch < utf8.RuneSelf {
				sb.WriteByte(ch)
				index++
			} else {
				r, sz := utf8.DecodeRuneInString(source[index:])
				sb.WriteRune(r)
				index += sz
			}
			continue
		}
		index++
		if index >= len(source) {
			break
		}
		esc := source[index]
		index++
		switch esc {
		case '\\':
			sb.WriteByte('\\')
		case '"':
			sb.WriteByte('"')
		case '\'':
			sb.WriteByte('\'')
		case 'n':
			sb.WriteByte('\n')
		case 'r':
			sb.WriteByte('\r')
		case 't':
			sb.WriteByte('\t')
		case 'b':
			sb.WriteByte('\b')
		case 'f':
			sb.WriteByte('\f')
		case 'v':
			sb.WriteByte('\v')
		case '0':
			sb.WriteByte(0)
		case 'x':
			if index+2 > len(source) {
				return "", index, errors.New("truncated hex escape")
			}
			v, err := strconv.ParseUint(source[index:index+2], 16, 32)
			if err != nil {
				return "", index, err
			}
			sb.WriteRune(rune(v))
			index += 2
		case 'u':
			if index < len(source) && source[index] == '{' {
				relEnd := strings.IndexByte(source[index+1:], '}')
				if relEnd < 0 {
					return "", index, errors.New("unterminated unicode escape")
				}
				end := index + 1 + relEnd
				cp, err := strconv.ParseUint(source[index+1:end], 16, 32)
				if err != nil {
					return "", index, err
				}
				sb.WriteRune(rune(cp))
				index = end + 1
			} else {
				if index+4 > len(source) {
					return "", index, errors.New("truncated unicode escape")
				}
				v, err := strconv.ParseUint(source[index:index+4], 16, 32)
				if err != nil {
					return "", index, err
				}
				sb.WriteRune(rune(v))
				index += 4
			}
		default:
			sb.WriteByte(esc)
		}
	}
	return "", index, errors.New("unterminated Comix JS string")
}

func balancedBlock(source string, start int, open, closeCh byte) (string, int, error) {
	depth := 0
	index := start
	for index < len(source) {
		ch := source[index]
		switch ch {
		case '"', '\'':
			_, next, err := readJSString(source, index)
			if err != nil {
				return "", index, err
			}
			index = next
		case open:
			depth++
			index++
		case closeCh:
			depth--
			index++
			if depth == 0 {
				return source[start:index], index, nil
			}
		default:
			index++
		}
	}
	return "", index, errors.New("unclosed Comix data block")
}

func parseSecureIntConstants(source string) map[string]int64 {
	type entry struct {
		val       int64
		ambiguous bool
	}
	values := make(map[string]entry)
	offset := 0
	for offset < len(source) {
		loc := comixSecureIntDeclRe.FindStringSubmatchIndex(source[offset:])
		if loc == nil {
			break
		}
		matchEnd := offset + loc[1]
		// 模拟正向先行断言 (?=[,;})\s]) 且不消耗分隔符
		if matchEnd < len(source) {
			nextCh := source[matchEnd]
			isDelim := nextCh == ',' || nextCh == ';' || nextCh == '}' || nextCh == ')' || isASCIIOrUnicodeSpace(source, matchEnd)
			if isDelim {
				name := source[offset+loc[2] : offset+loc[3]]
				tok := source[offset+loc[4] : offset+loc[5]]
				if parsed, ok := parseIntLiteral(tok); ok {
					if existing, exists := values[name]; !exists {
						values[name] = entry{val: parsed}
					} else if !existing.ambiguous && existing.val != parsed {
						values[name] = entry{ambiguous: true}
					}
				}
			}
		}
		if matchEnd <= offset {
			offset++
		} else {
			offset = matchEnd
		}
	}
	out := make(map[string]int64, len(values))
	for k, e := range values {
		if !e.ambiguous {
			out[k] = e.val
		}
	}
	return out
}

func parseIntLiteral(token string) (int64, bool) {
	if strings.HasPrefix(token, "0x") || strings.HasPrefix(token, "0X") {
		u, err := strconv.ParseUint(token[2:], 16, 64)
		if err != nil {
			return 0, false
		}
		return int64(u), true
	}
	v, err := strconv.ParseInt(token, 10, 64)
	if err == nil {
		return v, true
	}
	u, err := strconv.ParseUint(token, 10, 64)
	if err != nil {
		return 0, false
	}
	return int64(u), true
}

func resolveIntToken(token string, intConstants map[string]int64) (int, bool) {
	if v, ok := parseIntLiteral(token); ok {
		return int(int32(v)), true
	}
	if v, ok := intConstants[token]; ok {
		return int(int32(v)), true
	}
	return 0, false
}

func extractVMCall(body string) (string, []string, bool) {
	loc := comixVMReturnCallRe.FindStringSubmatchIndex(body)
	if loc == nil {
		return "", nil, false
	}
	argsBlock, _, err := balancedBlock(body, loc[1]-1, '(', ')')
	if err != nil {
		return "", nil, false
	}
	return body[loc[2]:loc[3]], splitTopLevelArgs(argsBlock[1 : len(argsBlock)-1]), true
}

func splitTopLevelArgs(argsText string) []string {
	var result []string
	depthParen, depthBrace, depthBracket := 0, 0, 0
	start := 0
	for i := 0; i < len(argsText); {
		switch argsText[i] {
		case '"', '\'':
			_, next, err := readJSString(argsText, i)
			if err != nil {
				i++
			} else {
				i = next
			}
		case '(':
			depthParen++
			i++
		case ')':
			depthParen--
			i++
		case '{':
			depthBrace++
			i++
		case '}':
			depthBrace--
			i++
		case '[':
			depthBracket++
			i++
		case ']':
			depthBracket--
			i++
		case ',':
			if depthParen == 0 && depthBrace == 0 && depthBracket == 0 {
				result = append(result, strings.TrimSpace(argsText[start:i]))
				start = i + 1
			}
			i++
		default:
			i++
		}
	}
	if start <= len(argsText) {
		tail := strings.TrimSpace(argsText[start:])
		if tail != "" || len(result) > 0 {
			result = append(result, tail)
		}
	}
	return result
}

func canonicalSlotKey(expr string) string {
	open := strings.IndexByte(expr, '[')
	closeIdx := strings.LastIndexByte(expr, ']')
	if open < 0 || closeIdx <= open {
		return comixWhitespaceRe.ReplaceAllString(expr, "")
	}
	arrayName := strings.TrimSpace(expr[:open])
	inner := expr[open+1 : closeIdx]
	tokens := comixSlotTokenRe.FindAllString(inner, -1)
	sort.Strings(tokens)
	return arrayName + "[" + strings.Join(tokens, ",") + "]"
}

func u32le(b []byte, offset int) uint32 {
	at := func(i int) uint32 {
		if i < len(b) {
			return uint32(b[i])
		}
		return 0
	}
	return at(offset) | (at(offset+1) << 8) | (at(offset+2) << 16) | (at(offset+3) << 24)
}

func applyShift32(value uint32, op string, shift uint) uint32 {
	if op == "<<" {
		return value ^ (value << shift)
	}
	return value ^ (value >> shift)
}

func jsNumber(value string, anchorLeading bool) float64 {
	trimmed := strings.TrimLeftFunc(value, unicode.IsSpace)
	re := comixLeadingNumRe
	if anchorLeading {
		re = comixLeadingAnchorRe
	}
	m := re.FindString(trimmed)
	if m == "" {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func decodeLegacyString(value string) string {
	var sb strings.Builder
	sb.Grow(len(value))
	for i := 0; i < len(value); i++ {
		ch := value[i]
		idx := strings.IndexByte(comixCustomAlpha, ch)
		if idx >= 0 {
			sb.WriteByte(comixStandardAlpha[idx])
		} else {
			sb.WriteByte(ch)
		}
	}
	raw := strings.TrimRight(sb.String(), "=")
	decoded, err := base64.RawStdEncoding.DecodeString(raw)
	if err != nil {
		return ""
	}
	return string(decoded)
}

type comixExpr struct {
	text          string
	decode        func(int) string
	anchorLeading bool
	index         int
}

func (e *comixExpr) evaluate() (float64, error) {
	val, err := e.additive()
	if err != nil {
		return 0, err
	}
	if e.index != len(e.text) {
		return 0, fmt.Errorf("unexpected Comix expression at %d", e.index)
	}
	return val, nil
}

func (e *comixExpr) additive() (float64, error) {
	val, err := e.multiplicative()
	if err != nil {
		return 0, err
	}
	for {
		if e.consume('+') {
			rhs, err := e.multiplicative()
			if err != nil {
				return 0, err
			}
			val += rhs
		} else if e.consume('-') {
			rhs, err := e.multiplicative()
			if err != nil {
				return 0, err
			}
			val -= rhs
		} else {
			return val, nil
		}
	}
}

func (e *comixExpr) multiplicative() (float64, error) {
	val, err := e.unary()
	if err != nil {
		return 0, err
	}
	for {
		if e.consume('*') {
			rhs, err := e.unary()
			if err != nil {
				return 0, err
			}
			val *= rhs
		} else if e.consume('/') {
			rhs, err := e.unary()
			if err != nil {
				return 0, err
			}
			val /= rhs
		} else {
			return val, nil
		}
	}
}

func (e *comixExpr) unary() (float64, error) {
	if e.consume('+') {
		return e.unary()
	}
	if e.consume('-') {
		v, err := e.unary()
		return -v, err
	}
	return e.primary()
}

func (e *comixExpr) primary() (float64, error) {
	if e.consume('(') {
		v, err := e.additive()
		if err != nil {
			return 0, err
		}
		if !e.consume(')') {
			return 0, errors.New("expected ')'")
		}
		return v, nil
	}
	if e.index >= len(e.text) {
		return 0, errors.New("unexpected end of expression")
	}
	if e.text[e.index] >= '0' && e.text[e.index] <= '9' {
		start := e.index
		for e.index < len(e.text) && e.text[e.index] >= '0' && e.text[e.index] <= '9' {
			e.index++
		}
		return strconv.ParseFloat(e.text[start:e.index], 64)
	}
	start := e.index
	for e.index < len(e.text) {
		ch := e.text[e.index]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '$' {
			e.index++
		} else {
			break
		}
	}
	name := e.text[start:e.index]
	if name == "" || !e.consume('(') {
		return 0, errors.New("expected function call")
	}
	if name == "parseInt" {
		v, err := e.primary()
		if err != nil {
			return 0, err
		}
		if !e.consume(')') {
			return 0, errors.New("expected ')' after parseInt")
		}
		return v, nil
	}
	numStart := e.index
	for e.index < len(e.text) && e.text[e.index] >= '0' && e.text[e.index] <= '9' {
		e.index++
	}
	arg, err := strconv.Atoi(e.text[numStart:e.index])
	if err != nil {
		return 0, err
	}
	if !e.consume(')') {
		return 0, errors.New("expected ')' after decode call")
	}
	return jsNumber(e.decode(arg), e.anchorLeading), nil
}

func (e *comixExpr) consume(expected byte) bool {
	if e.index >= len(e.text) || e.text[e.index] != expected {
		return false
	}
	e.index++
	return true
}

type comixByteReader struct {
	bytes  []byte
	pos    int
	failed bool
}

func (r *comixByteReader) hasRemaining() bool { return r.pos < len(r.bytes) }

func (r *comixByteReader) u8() int {
	if r.pos >= len(r.bytes) {
		r.failed = true
		return 0
	}
	v := int(r.bytes[r.pos])
	r.pos++
	return v
}

func (r *comixByteReader) i8() int {
	if r.pos >= len(r.bytes) {
		r.failed = true
		return 0
	}
	v := int(int8(r.bytes[r.pos]))
	r.pos++
	return v
}

func (r *comixByteReader) u16() int {
	return r.u8() | (r.u8() << 8)
}

func (r *comixByteReader) i16() int {
	v := r.u16()
	if v > 32767 {
		return v - 65536
	}
	return v
}

func (r *comixByteReader) i32() int {
	return int(int32(uint32(r.u16()) | (uint32(r.u16()) << 16)))
}

func (r *comixByteReader) u32() uint32 {
	return uint32(int32(r.i32()))
}

func (r *comixByteReader) f64() float64 {
	lo := uint64(uint32(r.i32()))
	hi := uint64(uint32(r.i32())) << 32
	return math.Float64frombits(hi | lo)
}

func (r *comixByteReader) varInt(unsigned bool) int {
	var value uint32
	var shift uint
	for {
		b := uint32(r.u8())
		if r.failed {
			return 0
		}
		value |= (b & 0x7f) << shift
		shift += 7
		if b < 128 {
			break
		}
	}
	if unsigned {
		return int(int32(value))
	}
	return int(int32((value >> 1) ^ -(value & 1)))
}

func (r *comixByteReader) skipLeb7() {
	for !r.failed && r.u8() >= 128 {
	}
}

func (r *comixByteReader) t6() int {
	return r.varInt(true) - 1
}

func (r *comixByteReader) t7() int {
	b := r.u8()
	if b < 248 {
		return b
	}
	return 248 + (((b - 248) << 8) | r.u8())
}

func (r *comixByteReader) skip(count int) {
	if count < 0 || r.pos+count > len(r.bytes) {
		r.failed = true
		return
	}
	r.pos += count
}

func (r *comixByteReader) plainString() string {
	length := r.varInt(false)
	if r.failed || length < 0 || r.pos+length > len(r.bytes) {
		r.failed = true
		return ""
	}
	s := string(r.bytes[r.pos : r.pos+length])
	r.pos += length
	return s
}

func (r *comixByteReader) xorString(idx int, seed int32, spec secureReaderSpec) string {
	length := r.varInt(false)
	if r.failed || length < 0 || r.pos+length > len(r.bytes) {
		r.failed = true
		return ""
	}
	x := uint32(seed) ^ (spec.strMul * uint32(idx))
	if x == 0 {
		x = 1
	}
	out := make([]byte, length)
	for i := 0; i < length; i++ {
		x = applyShift32(x, spec.sxOp1, spec.sx1)
		x = applyShift32(x, spec.sxOp2, spec.sx2)
		x = applyShift32(x, spec.sxOp3, spec.sx3)
		out[i] = byte(r.u8()) ^ byte(x&0xff)
	}
	return string(out)
}

type orderedSet struct {
	items []string
	seen  map[string]bool
}

func newOrderedSet() *orderedSet {
	return &orderedSet{seen: make(map[string]bool)}
}

func (s *orderedSet) add(v string) {
	if v == "" || s.seen[v] {
		return
	}
	s.seen[v] = true
	s.items = append(s.items, v)
}

func submatchAt(src string, loc []int, group int) string {
	i := group * 2
	if i+1 >= len(loc) || loc[i] < 0 || loc[i+1] < 0 {
		return ""
	}
	return src[loc[i]:loc[i+1]]
}
