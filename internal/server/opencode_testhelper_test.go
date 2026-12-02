package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
)

// opencodeTestRequest 构造测试请求。回环闸与独立入口都已移除，这里只剩薄封装，
// 保留是为了让各测试的调用点保持简洁。
func opencodeTestRequest(method, target string, body io.Reader) *http.Request {
	return httptest.NewRequest(method, target, body)
}

// opencodeModelFieldRe 匹配请求体里的 model 字段（只用于给测试请求补前缀）。
var opencodeModelFieldRe = regexp.MustCompile(`"model"\s*:\s*"([^"]*)"`)

// opencodePrefixModel 给 chat 请求体的 model 补 opencode: 前缀。
//
// 统一入口要求调用方自己在 model 上带 opencode: 前缀，测试必须模拟这一点。
// 用字符串替换而不是 JSON 反序列化再序列化：后者会重排字段顺序，让「上游收到的
// body 与预期逐字相同」这类断言失去意义。
func opencodePrefixModel(body string) string {
	if !opencodeModelFieldRe.MatchString(body) {
		return body // 无 model 字段（非法 JSON / {}）：原样交给入口按既有口径处理
	}
	return opencodeModelFieldRe.ReplaceAllStringFunc(body, func(s string) string {
		sub := opencodeModelFieldRe.FindStringSubmatch(s)
		if sub == nil || strings.HasPrefix(sub[1], openCodeModelPrefix) {
			return s
		}
		return `"model":"` + openCodeModelPrefix + sub[1] + `"`
	})
}

// opencodeChatRequest 构造经统一入口的 opencode chat 请求：
// POST /v1/chat/completions，model 带 opencode: 前缀。
func opencodeChatRequest(body string) *http.Request {
	return opencodeTestRequest("POST", "/v1/chat/completions",
		strings.NewReader(opencodePrefixModel(body)))
}
