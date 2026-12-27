package server

import (
	"encoding/json"
	"io"
	"net/http"

	"app.missu/core/pkg/contract"
)

// Envelope 是强类型的统一 JSON 响应信封，便于测试或 Go 客户端反序列化。
type Envelope[T any] struct {
	OK    bool               `json:"ok"`
	Data  T                  `json:"data,omitempty"`
	Error *contract.APIError `json:"error,omitempty"`
}

// Response 是服务端统一输出的 JSON 响应体。
type Response struct {
	OK    bool               `json:"ok"`
	Data  any                `json:"data,omitempty"`
	Error *contract.APIError `json:"error,omitempty"`
}

// WriteOK 输出 HTTP 200 及 `{ "ok": true, "data": data }`。
func WriteOK(w http.ResponseWriter, data any) {
	WriteJSON(w, http.StatusOK, data)
}

// WriteJSON 输出指定状态码及 `{ "ok": true, "data": data }`。
func WriteJSON(w http.ResponseWriter, status int, data any) {
	writeEnvelope(w, status, Response{OK: true, Data: data})
}

// WriteError 将任意 error 映射为 contract.APIError 并输出 `{ "ok": false, "error": ... }`。
func WriteError(w http.ResponseWriter, err error) {
	ae := contract.AsAPIError(err)
	if ae == nil {
		ae = &contract.APIError{
			Code:      contract.ErrInternal,
			Detail:    "unknown error",
			Retryable: false,
		}
	}
	status := HTTPStatusForError(ae)
	writeEnvelope(w, status, Response{OK: false, Error: ae})
}

// HTTPStatusForError 将冻结的 contract.ErrorCode 映射为语义清晰的本地 HTTP 状态码。
func HTTPStatusForError(ae *contract.APIError) int {
	if ae == nil {
		return http.StatusInternalServerError
	}
	switch ae.Code {
	case contract.ErrInvalidArgument:
		return http.StatusBadRequest
	case contract.ErrInvalidCredentials, contract.ErrSessionExpired:
		return http.StatusUnauthorized
	case contract.ErrChallengeRequired, contract.ErrChallengeCancelled:
		return http.StatusForbidden
	case contract.ErrNotFound:
		return http.StatusNotFound
	case contract.ErrUnsupported:
		return http.StatusNotImplemented
	case contract.ErrHTTPStatus, contract.ErrNetwork, contract.ErrParseEmpty:
		return http.StatusBadGateway
	case contract.ErrInternal:
		return http.StatusInternalServerError
	default:
		if ae.HTTPStatus >= 400 && ae.HTTPStatus < 600 {
			return ae.HTTPStatus
		}
		return http.StatusInternalServerError
	}
}

// DecodeJSON 解析请求体 JSON；格式错误时返回 contract.ErrInvalidArgument。
func DecodeJSON(r *http.Request, dst any) error {
	if r == nil || r.Body == nil {
		return &contract.APIError{
			Code:      contract.ErrInvalidArgument,
			Detail:    "empty request body",
			Retryable: false,
		}
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(dst); err != nil {
		return &contract.APIError{
			Code:      contract.ErrInvalidArgument,
			Detail:    err.Error(),
			Retryable: false,
			Cause:     err,
		}
	}
	return nil
}

func writeEnvelope(w http.ResponseWriter, status int, payload Response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
