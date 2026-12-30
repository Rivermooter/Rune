package runeproto

// 错误码看第一位：0 成功，1xxxx bot 的请求写错，2xxxx Ford 自己出错，3xxxx 平台那边失败。
const (
	CodeOK          = 0
	CodeRateLimited = 30001 // 平台限流，可以重试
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

// Retryable 说明这个错误码值不值得稍后重试：Ford 自己出错和平台限流可以，其余不要。
func Retryable(code int) bool {
	return CodeClass(code) == 2 || code == CodeRateLimited
}
