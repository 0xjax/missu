package mediaproxy

import (
	"net/url"
	"strconv"
	"strings"
)

const (
	RouteImage     = "/proxy/image"
	RouteImageMeta = "/proxy/image-meta"
	RouteMedia     = "/proxy/media"
)

// ImageMeta 描述远程图片在解密/反拼图后的真实像素尺寸与垂直分片信息（供超长条漫分片渲染）。
type ImageMeta struct {
	Width       int `json:"width"`
	Height      int `json:"height"`
	SliceHeight int `json:"sliceHeight"`
	SliceCount  int `json:"sliceCount"`
}

// BuildImageURL 构造经过令牌校验的本地图片代理地址。
func BuildImageURL(baseURL, token, rawURL, referer, sourceID string) string {
	return buildProxyURL(baseURL, RouteImage, token, rawURL, referer, sourceID, nil)
}

// BuildImageSliceURL 构造请求指定垂直分片（0-indexed）的本地图片代理地址。
func BuildImageSliceURL(baseURL, token, rawURL, referer, sourceID string, sliceIndex, maxSliceHeight int) string {
	extra := url.Values{}
	extra.Set("slice", strconv.Itoa(sliceIndex))
	if maxSliceHeight > 0 {
		extra.Set("maxSliceHeight", strconv.Itoa(maxSliceHeight))
	}
	return buildProxyURL(baseURL, RouteImage, token, rawURL, referer, sourceID, extra)
}

// BuildImageMetaURL 构造获取图片尺寸与分片元数据的本地代理地址。
func BuildImageMetaURL(baseURL, token, rawURL, referer, sourceID string, maxSliceHeight int) string {
	extra := url.Values{}
	if maxSliceHeight > 0 {
		extra.Set("maxSliceHeight", strconv.Itoa(maxSliceHeight))
	}
	return buildProxyURL(baseURL, RouteImageMeta, token, rawURL, referer, sourceID, extra)
}

// BuildMediaURL 构造经过令牌校验的本地流媒体（HLS / MP4）代理地址。
func BuildMediaURL(baseURL, token, rawURL, referer, sourceID string) string {
	return buildProxyURL(baseURL, RouteMedia, token, rawURL, referer, sourceID, nil)
}

func buildProxyURL(baseURL, route, token, rawURL, referer, sourceID string, extra url.Values) string {
	q := url.Values{}
	if token != "" {
		q.Set("t", token)
	}
	q.Set("u", rawURL)
	if referer != "" {
		q.Set("r", referer)
	}
	if sourceID != "" {
		q.Set("s", sourceID)
	}
	for k, vals := range extra {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	prefix := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return prefix + route + "?" + q.Encode()
}
