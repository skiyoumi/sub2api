package service

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// opsCyberPolicyKey 在 gin context 中携带 cyber_policy 命中标记。
// 由 gateway 服务层在检测到上游 error.code=="cyber_policy" 时设置，
// handler 在 Forward 返回后读取以触发风控记录、邮件与 tokens=0 用量行。
const opsCyberPolicyKey = "ops_cyber_policy"

// opsCyberPolicyChargeResultKey 保存本次请求的 cyber_policy 扣费结果，
// 既用于响应写回前追加客户端说明，也供 handler 异步写风控日志时复用，
// 避免同一命中被扣费两次或日志与响应金额不一致。
const opsCyberPolicyChargeResultKey = "ops_cyber_policy_charge_result"

// errOpenAICyberPolicyForwarded 表示 cyber_policy 已按当前端点格式透传给客户端
// （error 已写出/下发）。compat 路径 ForwardAsChatCompletions / ForwardAsAnthropic 出口
// 据此丢弃 result 并返回该哨兵，使 handler 落入 tokens=0 免费用量行（对齐 /v1/responses），
// 既不计费、也不 failover、不重复写响应。
var errOpenAICyberPolicyForwarded = errors.New("openai cyber_policy forwarded to client")

// CyberPolicyMark 记录一次 cyber_policy 硬阻断的上游证据。
type CyberPolicyMark struct {
	Code           string // 固定 "cyber_policy"
	Message        string // 上游 error.message
	Body           string // 上游 response.failed / 400 原始 body（已截断；未脱敏，ops_error 落库由 sanitizeErrorBodyForStorage、风控日志由 redactContentModerationSecrets 统一脱敏）
	UpstreamStatus int    // 上游 HTTP 状态（流式=200，非流式=400）
	UpstreamInTok  int    // 上游已报 input tokens（如有）
	UpstreamOutTok int    // 上游已报 output tokens（如有）
}

// MarkOpsCyberPolicy 记录 cyber 标记；首个写入生效，后续忽略（同一 turn 只记一次）。
// WS 多轮场景由 handler 在每个 turn 结束后调用 ClearOpsCyberPolicy 重置。
func MarkOpsCyberPolicy(c *gin.Context, mark CyberPolicyMark) {
	if c == nil {
		return
	}
	if GetOpsCyberPolicy(c) != nil {
		return
	}
	mark.Code = "cyber_policy"
	mark.Message = strings.TrimSpace(mark.Message)
	mark.Body = strings.TrimSpace(mark.Body)
	c.Set(opsCyberPolicyKey, &mark)
}

// GetOpsCyberPolicy 返回 cyber 标记，未命中（或已被 Clear）返回 nil。
func GetOpsCyberPolicy(c *gin.Context) *CyberPolicyMark {
	if c == nil {
		return nil
	}
	if v, ok := c.Get(opsCyberPolicyKey); ok {
		if m, ok := v.(*CyberPolicyMark); ok && m != nil {
			return m
		}
	}
	return nil
}

// ClearOpsCyberPolicy 清除 cyber 标记（typed-nil 覆盖；gin context 无并发安全的
// 删除原语，Set 走内部锁，与异步 GetOpsCyberPolicy 不构成 data race）。
// 仅 WS 多轮路径在 turn 收尾调用；HTTP 单请求路径不调用（context 随请求销毁，
// 且中间件 shouldSkipOpsErrorLogForCyber 依赖标记防双写）。
// WS 路径 clear 发生在中间件收尾之前，连接响应状态为 101，不触发中间件 status>=400
// 落库分支，故无双写/漏写。
func ClearOpsCyberPolicy(c *gin.Context) {
	if c == nil {
		return
	}
	c.Set(opsCyberPolicyKey, (*CyberPolicyMark)(nil))
}

// SetCyberPolicyCharger 注入 cyber_policy 固定扣费回调。
// HTTP 入口会在写回 cyber 错误前调用一次；WebSocket 入口不安装扣费回调，保持不扣费。
func (s *OpenAIGatewayService) SetCyberPolicyCharger(charger func(context.Context, *gin.Context, string) *CyberPolicyChargeResult) {
	if s == nil {
		return
	}
	s.cyberPolicyCharger = charger
}

// ChargeCyberPolicyForHTTP 在本次请求内只执行一次扣费，并把结果缓存在 gin context。
// 返回 nil 表示未启用扣费、不在审计范围、管理员/白名单或余额不足等未扣费情形。
func (s *OpenAIGatewayService) ChargeCyberPolicyForHTTP(ctx context.Context, c *gin.Context, model string) *CyberPolicyChargeResult {
	if c == nil {
		return nil
	}
	if value, ok := c.Get(opsCyberPolicyChargeResultKey); ok {
		result, _ := value.(*CyberPolicyChargeResult)
		return result
	}
	var result *CyberPolicyChargeResult
	if s != nil && s.cyberPolicyCharger != nil {
		result = s.cyberPolicyCharger(ctx, c, model)
	}
	c.Set(opsCyberPolicyChargeResultKey, result)
	return result
}

// GetCyberPolicyChargeResult 返回当前请求已记录的扣费结果（可能为 nil）。
func GetCyberPolicyChargeResult(c *gin.Context) *CyberPolicyChargeResult {
	if c == nil {
		return nil
	}
	value, ok := c.Get(opsCyberPolicyChargeResultKey)
	if !ok {
		return nil
	}
	result, _ := value.(*CyberPolicyChargeResult)
	return result
}

// AppendCyberPolicyChargeNote 把扣费说明追加到客户端错误文案末尾。
func AppendCyberPolicyChargeNote(message string, result *CyberPolicyChargeResult) string {
	note := CyberPolicyChargeClientNote(result)
	if note == "" {
		return message
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return note
	}
	return message + "\n" + note
}

// appendCyberPolicyChargeNoteToPayload 在 JSON 错误体或 SSE 事件 data 的 message
// 字段后追加扣费说明；非 JSON 原文则直接换行追加。
func appendCyberPolicyChargeNoteToPayload(payload []byte, result *CyberPolicyChargeResult) []byte {
	note := CyberPolicyChargeClientNote(result)
	if note == "" {
		return payload
	}
	if !gjson.ValidBytes(payload) {
		return []byte(string(payload) + "\n" + note)
	}
	path := ""
	for _, candidate := range []string{"error.message", "response.error.message", "message"} {
		if gjson.GetBytes(payload, candidate).Exists() {
			path = candidate
			break
		}
	}
	if path == "" {
		path = "error.message"
	}
	message := gjson.GetBytes(payload, path).String()
	updated, err := sjson.SetBytes(payload, path, AppendCyberPolicyChargeNote(message, result))
	if err != nil {
		return payload
	}
	return updated
}

// detectOpenAICyberPolicy 精确识别 cyber_policy（对齐 codex api_bridge.rs:145 /
// sse/responses.rs:529）。命中返回 (true, "cyber_policy", message)。
func detectOpenAICyberPolicy(payload []byte) (bool, string, string) {
	code := gjson.GetBytes(payload, "error.code").String()
	if code == "" {
		code = gjson.GetBytes(payload, "response.error.code").String()
	}
	if !strings.EqualFold(strings.TrimSpace(code), "cyber_policy") {
		return false, "", ""
	}
	msg := gjson.GetBytes(payload, "error.message").String()
	if msg == "" {
		msg = gjson.GetBytes(payload, "response.error.message").String()
	}
	return true, "cyber_policy", strings.TrimSpace(msg)
}

func markOpenAICyberPolicyEvent(c *gin.Context, payload []byte, upstreamStatus int, usage *OpenAIUsage) bool {
	hit, code, message := detectOpenAICyberPolicy(payload)
	if !hit {
		return false
	}
	mark := CyberPolicyMark{
		Code:           code,
		Message:        message,
		Body:           truncateString(string(payload), 4096),
		UpstreamStatus: upstreamStatus,
	}
	if usage != nil {
		mark.UpstreamInTok = usage.InputTokens
		mark.UpstreamOutTok = usage.OutputTokens
	}
	MarkOpsCyberPolicy(c, mark)
	return true
}
