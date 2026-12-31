package runeproto

import (
	"errors"
	"fmt"
)

// 错误码看第一位：0 成功，1xxxx 请求写错，2xxxx Ford 或接入端自己出错，3xxxx 平台那边失败。
const (
	CodeOK            = 0
	CodeBadParams     = 10001 // 参数不对
	CodeUnknownAction = 10002 // 不认识的动作
	CodeForbidden     = 10003 // 没权限：不在路由里、token 不对、不归这个接入端管
	CodeNotFound      = 10004 // 消息或文件不存在
	CodeOffline       = 20001 // 平台账号或接入端现在没连着，可以稍后重试
	CodeInternal      = 20002 // Ford 或接入端自己出错
	CodeTimeout       = 20003 // 等平台回复超时
	CodeRateLimited   = 30001 // 平台限流，可以重试
	CodeRejected      = 30002 // 平台拒绝（禁言、不是好友等）
	CodeUnsupported   = 30003 // 平台不支持这种内容
)

// CodeClass 返回错误码所在的段：0、1、2 或 3；不认识的码返回 -1。
func CodeClass(code int) int {
	switch {
	case code == 0:
		return 0
	case code >= 10000 && code < 20000:
		return 1
	case code >= 20000 && code < 30000:
		return 2
	case code >= 30000 && code < 40000:
		return 3
	default:
		return -1
	}
}

// Retryable 说明这个错误码值不值得稍后重试：2xxxx 和平台限流可以，其余不要。
func Retryable(code int) bool {
	return CodeClass(code) == 2 || code == CodeRateLimited
}

// Error 是带错误码的错误，会原样放进 result 帧。
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("%d: %s", e.Code, e.Msg) }

// Errorf 生成一个带错误码的错误。
func Errorf(code int, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// AsError 把任意错误换成带码的；没有码的算内部错误（20002）。
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: CodeInternal, Msg: err.Error()}
}
