package comic

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"regexp"
	"sort"
	"strings"
	"sync"

	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

const (
	comixDefaultBaseURL = "https://comix.li"
	comixPortalURL      = "https://mycomix.info/"
	comixKeySize        = 1024
	comixMaterialSize   = 1088
	comixDefaultKeyID   = "s3e"

	// NOTE: 2026-12-20 实测 comix.li (build: tqblsl) 的 secure-tqblsl 导出 1088 字节材料（kid=s3e），与双 SHA-256 + 1024B XOR 算法兼容。
	comixDefaultMaterialB64 = "wSaeweMYWHY1ng6i7zZqBlV4zslpIYTzPPC/LL8UYXA4aXS+6Naj0Rw9qKBTpn5AW8UT6dKQpdGpAZXB3DH+Iqwitn5OVKX8dDxmFEuIe5UvJwLpCUDhHs4KmDpG634/8FACjNw6KnYhA1uzYt6OmDtWiwUkRWnwWIvhsGN7oLeWsznqevcfrNlD4xz+pJ9Mkv2Vkn4oOqajElhaZSAmfe4rv3axABTEWPNLre+vQ9pBiuypcTSzC9Rg41o6cqgFeJAm4wMO0bnDJQgYd/S1zHADNFWzv83UPwBbmww1YFz5ZNtKSE5d6noABAmv1SxnW9Gw3jCYPwp6vM2bv8Dg2O6HRk5CUaqUEOXFmDTMCCG8ozZT7sdmqRTmGPC1IbDDVcusxuumFpitxGM8uICcRduoOhkVr70zqFr6RaY43K2s19QAUmx3IScjup9fn/KjqRH/pRJNkpoCLFTDVNow73OSKxX/CVRt9tItUEi/1NhOUoSNEiNi86COAXWtU8xULfVPKW6IyBJu4yRGSukk60UEAhPcDaJU6rL6ghAi/YoWb86ylGH1Z5g/d6HbqBwmgHCR9m8bjqR/eTjPZcA7gelc2AoALuJ69kOErZQt5ZRQrgWIs0IRyaNSLMYyB2tSOVvm3jmDnZYeArBXQRFWLT17qj8Z4jp5CPGJl9UYg6p0XGF7B5OPMFNWcD+wGWvFvJioQjZSXm5tN21z5Y08VvLoI5R6tY76RxcopKywPAm5N8IkRI4/hCcQp5pWyKXugiayIuh79pzY6wdRWIRYOga6sOPLP+1SNOq6YpqGA5Z7GN91fpYDUtmQjFj9oDZs75v2ly8aMbv97QsdY7EeMGWYAQ8SUmYTyOvLqAiLM0Ih0gfi6Dho+u7Ync04sZqjtjLX6Sshewgol7sfioGow/M71E8Hu5A+wKH/vV1xH3e7/nNEyTch2ezncKlsATdyn1rvEib/xKRwCUUoO/VeJgookW1V1tpoCd+JVJnb1hcHlrWA/nkIZE2+vGg1yM47e2Z2KNoHcELlR6zTdqh/WLturnO3q6NCo3adgBmG6c5vNGchxjrD2R4wWsDmYqZ5OzQdK/dlgUcMberoND2rnUNoBz0fSAdvQuL6ik+1EVQIFH1BSk3UZ4hujAtv+hcPeXOkIpPIZhTl80qcGnrND4YuK+qgYTFfTgQA0SRg9o1dMojPJ1Xzm9TU6HRKqxfHl8wkSgADw7oQirYYhduYF8QRYk0Tn8tYBST3cn/S1RpMdfCO2/j8AxYk1tHy/ZzGoTIuXk2CV4FsbxzRwrugtzKLHHYE2WCqdypsNAys6QQdO7icnmttUhXMTDYUbGvgcHMQy5x7EV3L7I5zCiUb4wDUAegYmOYqG+hy+P3yChaCQavzpsoJhnT3q0xAtLjcsVH/kiLPHt6mWSTmgf0d+MwiZZ2L2xaBzuQ1SEv2ekA="
)

var (
	comixPortalDomainRe = regexp.MustCompile(`https://comix\.[a-z]{2,6}(?:/|"|')`)
	comixSecureScriptRe = regexp.MustCompile(`(?:href|src)="([^"]*secure-[^"]+\.js)"`)
	comixMainScriptRe   = regexp.MustCompile(`<script[^>]+src="([^"]*main-[^"]+\.js)"`)
	comixSecureImportRe = regexp.MustCompile(`from"\./(secure-[^"]+\.js)"`)
	comixAPIScriptRe    = regexp.MustCompile(`from"\./(apicore-[^"]+\.js)"`)

	comixSHA256K = [64]uint32{
		0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5,
		0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
		0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
		0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
		0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc,
		0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
		0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7,
		0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
		0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
		0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
		0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3,
		0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
		0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5,
		0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
		0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
		0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
	}
)

// ComixMaterial 持有 1088 字节签名/解密材料及其密钥版本标识（kid）。
type ComixMaterial struct {
	Bytes []byte
	KeyID string
}

// ComixCrypto 管理 Comix 的当前域名、1088B 签名材料、单飞刷新与请求签名/响应解密。
type ComixCrypto struct {
	mu            sync.RWMutex
	activeBaseURL string
	material      ComixMaterial
	refreshMu     sync.Mutex
}

// NewComixCrypto 使用内置默认 s3e 材料与默认域名创建 ComixCrypto 实例。
func NewComixCrypto() *ComixCrypto {
	raw, err := base64.StdEncoding.DecodeString(comixDefaultMaterialB64)
	if err != nil || len(raw) != comixMaterialSize {
		panic("comic: invalid built-in comix material")
	}
	return &ComixCrypto{
		activeBaseURL: comixDefaultBaseURL,
		material: ComixMaterial{
			Bytes: raw,
			KeyID: comixDefaultKeyID,
		},
	}
}

// ActiveBaseURL 返回当前生效的 Comix 根地址。
func (c *ComixCrypto) ActiveBaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.activeBaseURL
}

// SetActiveBaseURL 设置当前 Comix 根地址（主要用于测试或覆盖）。
func (c *ComixCrypto) SetActiveBaseURL(baseURL string) {
	c.mu.Lock()
	c.activeBaseURL = strings.TrimRight(baseURL, "/")
	c.mu.Unlock()
}

// CurrentMaterial 返回当前签名材料的快照。
func (c *ComixCrypto) CurrentMaterial() ComixMaterial {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cp := make([]byte, len(c.material.Bytes))
	copy(cp, c.material.Bytes)
	return ComixMaterial{Bytes: cp, KeyID: c.material.KeyID}
}

// SetMaterial 替换当前签名材料（主要用于单测与外部注入）。
func (c *ComixCrypto) SetMaterial(updated ComixMaterial) {
	cp := make([]byte, len(updated.Bytes))
	copy(cp, updated.Bytes)
	c.mu.Lock()
	c.material = ComixMaterial{Bytes: cp, KeyID: updated.KeyID}
	c.mu.Unlock()
}

// TryRefresh 尝试在线刷新 Comix 域名与签名材料；刷新失败时返回 false，由调用方保留原 HTTP 403 语义。
func (c *ComixCrypto) TryRefresh(ctx context.Context, client *netx.SourceHTTPClient, failedKeyID string) bool {
	return c.Refresh(ctx, client, failedKeyID) == nil
}

// Refresh 以单飞互斥锁拉取最新脚本并解析替换当前域名与签名材料。
func (c *ComixCrypto) Refresh(ctx context.Context, client *netx.SourceHTTPClient, failedKeyID string) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	if failedKeyID != "" && c.CurrentMaterial().KeyID != failedKeyID {
		return nil
	}
	base, home, err := c.resolveBaseAndHome(ctx, client)
	if err != nil {
		return err
	}
	scriptSource, err := c.fetchKeyScript(ctx, client, base, home)
	if err != nil {
		return err
	}
	updated, err := ParseComixMaterial(scriptSource)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.activeBaseURL = base
	c.material = updated
	c.mu.Unlock()
	return nil
}

func (c *ComixCrypto) fetchKeyScript(ctx context.Context, client *netx.SourceHTTPClient, base, home string) (string, error) {
	if m := comixSecureScriptRe.FindStringSubmatch(home); len(m) >= 2 {
		secureURL := htmlx.ResolveURL(base+"/", m[1])
		return client.Get(ctx, secureURL, netx.WithReferer(base+"/"))
	}
	mainMatch := comixMainScriptRe.FindStringSubmatch(home)
	if len(mainMatch) < 2 {
		return "", errors.New("missing Comix main script")
	}
	mainURL := htmlx.ResolveURL(base+"/", mainMatch[1])
	mainSource, err := client.Get(ctx, mainURL, netx.WithReferer(base+"/"))
	if err != nil {
		return "", err
	}
	if m := comixSecureImportRe.FindStringSubmatch(mainSource); len(m) >= 2 {
		secureURL := htmlx.ResolveURL(mainURL, m[1])
		return client.Get(ctx, secureURL, netx.WithReferer(mainURL))
	}
	apiMatch := comixAPIScriptRe.FindStringSubmatch(mainSource)
	if len(apiMatch) < 2 {
		return "", errors.New("missing Comix API script")
	}
	apiURL := htmlx.ResolveURL(mainURL, apiMatch[1])
	apiSource, err := client.Get(ctx, apiURL, netx.WithReferer(mainURL))
	if err != nil {
		return "", err
	}
	if m := comixSecureImportRe.FindStringSubmatch(apiSource); len(m) >= 2 {
		secureURL := htmlx.ResolveURL(apiURL, m[1])
		return client.Get(ctx, secureURL, netx.WithReferer(apiURL))
	}
	return apiSource, nil
}

func (c *ComixCrypto) resolveBaseAndHome(ctx context.Context, client *netx.SourceHTTPClient) (string, string, error) {
	current := c.ActiveBaseURL()
	currentHome, currentErr := client.Get(ctx, current+"/", netx.WithReferer(current))
	if currentErr == nil && hasComixScripts(currentHome) {
		return current, currentHome, nil
	}
	portal, _ := client.Get(ctx, comixPortalURL, netx.WithReferer(comixPortalURL))
	seen := make(map[string]struct{})
	for _, raw := range comixPortalDomainRe.FindAllString(portal, -1) {
		candidate := strings.TrimRight(raw[:len(raw)-1], "/")
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		html, err := client.Get(ctx, candidate+"/", netx.WithReferer(candidate))
		if err == nil && hasComixScripts(html) {
			c.SetActiveBaseURL(candidate)
			return candidate, html, nil
		}
	}
	if currentErr == nil {
		return current, currentHome, nil
	}
	fallback, err := client.Get(ctx, current+"/", netx.WithReferer(current))
	if err != nil {
		return "", "", err
	}
	return current, fallback, nil
}

func hasComixScripts(html string) bool {
	return comixSecureScriptRe.MatchString(html) || comixMainScriptRe.MatchString(html)
}

// Sign 使用当前材料为 Comix 请求路径与查询参数生成 `{kid}.{base64url[:16]}` 签名。
func (c *ComixCrypto) Sign(path string, params [][2]string) string {
	return SignComix(path, params, c.CurrentMaterial())
}

// SignComix 使用指定材料执行预置 IV 双 SHA-256 签名，返回 `{kid}.{base64url[:16]}`。
func SignComix(path string, params [][2]string, mat ComixMaterial) string {
	sorted := make([][2]string, len(params))
	copy(sorted, params)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i][0] < sorted[j][0]
	})
	var canonical strings.Builder
	for i, p := range sorted {
		if i > 0 {
			canonical.WriteByte('&')
		}
		canonical.WriteString(p[0])
		canonical.WriteByte('=')
		canonical.WriteString(p[1])
	}
	input := path
	if canonical.Len() > 0 {
		input = path + "?" + canonical.String()
	}
	inner := comixPreseededSHA256(mat.Bytes[:32], []byte(input))
	outer := comixPreseededSHA256(mat.Bytes[32:64], inner)
	hash := base64.RawURLEncoding.EncodeToString(outer)
	if len(hash) > 16 {
		hash = hash[:16]
	}
	return mat.KeyID + "." + hash
}

// Decrypt 使用当前材料解密 Comix 响应中的 `e` 字段。
func (c *ComixCrypto) Decrypt(value string) (string, error) {
	return DecryptComix(value, c.CurrentMaterial())
}

// DecryptComix 使用指定 1088 字节材料（后 1024 字节循环 XOR 密钥）解密密文载荷。
func DecryptComix(value string, mat ComixMaterial) (string, error) {
	normalized := strings.ReplaceAll(strings.ReplaceAll(value, "-", "+"), "_", "/")
	normalized = strings.TrimRight(normalized, "=")
	encrypted, err := base64.RawStdEncoding.DecodeString(normalized)
	if err != nil {
		return "", fmt.Errorf("comix decrypt base64: %w", err)
	}
	if len(encrypted) < 2 {
		return "", errors.New("invalid Comix payload")
	}
	if len(mat.Bytes) < 64+comixKeySize {
		return "", errors.New("invalid Comix key material")
	}
	key := mat.Bytes[64:]
	if len(key) != comixKeySize {
		return "", errors.New("invalid Comix key material")
	}
	rotation := ((int(encrypted[0]) << 8) | int(encrypted[1])) % comixKeySize
	out := make([]byte, len(encrypted)-2)
	for i := range out {
		out[i] = encrypted[i+2] ^ key[(i+rotation)%comixKeySize]
	}
	return string(out), nil
}

// encryptForTest 供离线单测构造与当前材料匹配的密文响应。
func (c *ComixCrypto) encryptForTest(plain string, rotation int) string {
	mat := c.CurrentMaterial()
	key := mat.Bytes[64:]
	raw := []byte(plain)
	out := make([]byte, len(raw)+2)
	out[0] = byte((rotation >> 8) & 0xff)
	out[1] = byte(rotation & 0xff)
	for i, b := range raw {
		out[i+2] = b ^ key[(i+rotation)%comixKeySize]
	}
	return base64.StdEncoding.EncodeToString(out)
}

// comixPreseededSHA256 实现带自定义 8×uint32 初始状态及 +64 字节长度填充的 SHA-256。
func comixPreseededSHA256(initial []byte, message []byte) []byte {
	var state [8]uint32
	for i := 0; i < 8; i++ {
		state[i] = binary.BigEndian.Uint32(initial[i*4 : i*4+4])
	}
	paddedLen := ((len(message) + 9 + 63) / 64) * 64
	padded := make([]byte, paddedLen)
	copy(padded, message)
	padded[len(message)] = 0x80
	bitLen := uint64(len(message)+64) * 8
	binary.BigEndian.PutUint64(padded[paddedLen-8:], bitLen)

	var schedule [64]uint32
	for offset := 0; offset < paddedLen; offset += 64 {
		block := padded[offset : offset+64]
		for i := 0; i < 16; i++ {
			schedule[i] = binary.BigEndian.Uint32(block[i*4 : i*4+4])
		}
		for i := 16; i < 64; i++ {
			x := schedule[i-15]
			y := schedule[i-2]
			s0 := bits.RotateLeft32(x, -7) ^ bits.RotateLeft32(x, -18) ^ (x >> 3)
			s1 := bits.RotateLeft32(y, -17) ^ bits.RotateLeft32(y, -19) ^ (y >> 10)
			schedule[i] = schedule[i-16] + s0 + schedule[i-7] + s1
		}
		a, b, c, d := state[0], state[1], state[2], state[3]
		e, f, g, h := state[4], state[5], state[6], state[7]
		for i := 0; i < 64; i++ {
			choice := (e & f) ^ ((^e) & g)
			majority := (a & b) ^ (a & c) ^ (b & c)
			sum1 := bits.RotateLeft32(e, -6) ^ bits.RotateLeft32(e, -11) ^ bits.RotateLeft32(e, -25)
			sum0 := bits.RotateLeft32(a, -2) ^ bits.RotateLeft32(a, -13) ^ bits.RotateLeft32(a, -22)
			first := h + sum1 + choice + comixSHA256K[i] + schedule[i]
			second := sum0 + majority
			h = g
			g = f
			f = e
			e = d + first
			d = c
			c = b
			b = a
			a = first + second
		}
		state[0] += a
		state[1] += b
		state[2] += c
		state[3] += d
		state[4] += e
		state[5] += f
		state[6] += g
		state[7] += h
	}
	out := make([]byte, 32)
	for i := 0; i < 8; i++ {
		binary.BigEndian.PutUint32(out[i*4:i*4+4], state[i])
	}
	return out
}
