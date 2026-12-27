package contract

import (
	"errors"
	"fmt"
)

// ErrorCode 是跨端（Go 后端 <-> Windows MyGo / Android Kotlin）冻结的结构化错误码。
// NOTE: 后端只返回错误码与上下文值，不返回拼接好的本地化自然语言；UI 层按四语资源渲染。
type ErrorCode string

const (
	ErrChallengeRequired   ErrorCode = "CHALLENGE_REQUIRED"
	ErrChallengeCancelled  ErrorCode = "CHALLENGE_CANCELLED"
	ErrSessionExpired      ErrorCode = "SESSION_EXPIRED"
	ErrInvalidCredentials  ErrorCode = "INVALID_CREDENTIALS"
	ErrHTTPStatus          ErrorCode = "HTTP_STATUS"
	ErrNetwork             ErrorCode = "NETWORK_ERROR"
	ErrParseEmpty          ErrorCode = "PARSE_EMPTY"
	ErrNotFound            ErrorCode = "NOT_FOUND"
	ErrInvalidArgument     ErrorCode = "INVALID_ARGUMENT"
	ErrUnsupported         ErrorCode = "UNSUPPORTED"
	ErrInternal            ErrorCode = "INTERNAL_ERROR"
)

// APIError 统一承载后端业务错误与网络状态错误。
type APIError struct {
	Code       ErrorCode `json:"code"`
	HTTPStatus int       `json:"httpStatus,omitempty"`
	Source     string    `json:"source,omitempty"`
	Detail     string    `json:"detail,omitempty"`
	Retryable  bool      `json:"retryable"`
	Cause      error     `json:"-"`
}

func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.HTTPStatus > 0 {
		if e.Detail != "" {
			return fmt.Sprintf("%s (HTTP %d): %s", e.Code, e.HTTPStatus, e.Detail)
		}
		return fmt.Sprintf("%s (HTTP %d)", e.Code, e.HTTPStatus)
	}
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Detail)
	}
	return string(e.Code)
}

func (e *APIError) Unwrap() error { return e.Cause }

func NewChallengeError(source, detail string) *APIError {
	return &APIError{Code: ErrChallengeRequired, Source: source, Detail: detail, Retryable: true}
}

func NewSessionExpiredError(source string) *APIError {
	return &APIError{Code: ErrSessionExpired, Source: source, Retryable: true}
}

func NewInvalidCredentialsError(source string) *APIError {
	return &APIError{Code: ErrInvalidCredentials, Source: source, HTTPStatus: 401, Retryable: false}
}

func NewHTTPStatusError(source string, status int, bodySnippet string) *APIError {
	return &APIError{
		Code:       ErrHTTPStatus,
		Source:     source,
		HTTPStatus: status,
		Detail:     bodySnippet,
		Retryable:  status >= 500 || status == 429 || status == 408,
	}
}

func NewNetworkError(source string, cause error) *APIError {
	detail := ""
	if cause != nil {
		detail = cause.Error()
	}
	return &APIError{Code: ErrNetwork, Source: source, Detail: detail, Retryable: true, Cause: cause}
}

func NewParseEmptyError(source, detail string) *APIError {
	return &APIError{Code: ErrParseEmpty, Source: source, Detail: detail, Retryable: true}
}

func HasCode(err error, code ErrorCode) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Code == code
}

func AsAPIError(err error) *APIError {
	if err == nil {
		return nil
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae
	}
	return NewNetworkError("", err)
}
