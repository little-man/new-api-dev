package controller

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

var channelTestStatusCodePattern = regexp.MustCompile(`(?i)(?:status_code=|status code[:=]?\s+)(\d{3})`)

// channelTestFailureMessage renders an actionable channel-test failure for the
// admin UI. The upstream error is summarized for readability (the full payload
// stays in the server logs); a localized suggestion is appended only when the
// failure class is recognized. Response fields and error codes are unchanged.
func channelTestFailureMessage(c *gin.Context, channel *model.Channel, testModel string, result testResult) string {
	raw := ""
	if result.localErr != nil {
		raw = result.localErr.Error()
	} else if result.newAPIError != nil {
		raw = result.newAPIError.Error()
	}
	if result.context != nil {
		if used := result.context.GetString("channel_test_model"); used != "" {
			testModel = used
		}
	}
	message := i18n.T(c, i18n.MsgChannelTestFailed, map[string]any{
		"Id":    channel.Id,
		"Name":  channel.Name,
		"Model": testModel,
		"Error": summarizeChannelTestError(raw),
	})
	adviceKey := channelTestAdviceKey(result, raw)
	if adviceKey == "" {
		return message
	}
	return message + " " + i18n.T(c, adviceKey, map[string]any{})
}

func channelTestAdviceKey(result testResult, raw string) string {
	// GetErrorCode is nil-receiver safe.
	switch result.newAPIError.GetErrorCode() {
	case types.ErrorCodeModelPriceError:
		// The pricing copy already carries its own configuration guidance.
		return ""
	case types.ErrorCodeDoRequestFailed:
		return i18n.MsgChannelTestAdviceTransport
	case types.ErrorCodeConvertRequestFailed:
		return i18n.MsgChannelTestAdviceConvert
	}
	if strings.Contains(raw, "channel test is not supported") {
		return i18n.MsgChannelTestAdviceUnsupported
	}

	statusCode := 0
	if matches := channelTestStatusCodePattern.FindStringSubmatch(raw); len(matches) == 2 {
		statusCode, _ = strconv.Atoi(matches[1])
	}
	if statusCode == 0 && strings.Contains(raw, "Invalid URL") {
		statusCode = 404
	}
	if (statusCode == 429 || statusCode == 403) && isUpstreamQuotaError(raw) {
		return i18n.MsgChannelTestAdviceQuota
	}
	switch {
	case statusCode == 401 || statusCode == 403:
		return i18n.MsgChannelTestAdviceAuth
	case statusCode == 404:
		return i18n.MsgChannelTestAdviceNotFound
	case statusCode == 400:
		return i18n.MsgChannelTestAdviceBadRequest
	case statusCode == 429:
		return i18n.MsgChannelTestAdviceRateLimit
	case statusCode >= 500:
		return i18n.MsgChannelTestAdviceUpstream
	}
	return ""
}

func isUpstreamQuotaError(raw string) bool {
	lowered := strings.ToLower(raw)
	for _, marker := range []string{"insufficient_quota", "quota exceeded", "balance too low", "insufficient balance", "recharge", "free allocated quota", "quota exhausted"} {
		if strings.Contains(lowered, marker) {
			return true
		}
	}
	return false
}

// summarizeChannelTestError trims an upstream error to its status line plus the
// upstream's own message and error type, dropping the raw JSON body and trace
// ids from the UI. The full payload stays in the server logs.
func summarizeChannelTestError(raw string) string {
	head, body, found := strings.Cut(raw, ", body: ")
	if !found {
		return raw
	}
	jsonStart := strings.Index(body, "{")
	jsonEnd := strings.LastIndex(body, "}")
	if jsonStart < 0 || jsonEnd <= jsonStart {
		return raw
	}
	payload := []byte(body[jsonStart : jsonEnd+1])
	upstreamMessage := detectErrorMessageFromJSONBytes(payload)
	if upstreamMessage == "" {
		return raw
	}
	// The status line's ", message: ..." repeats the upstream message, which is
	// appended exactly once below.
	if statusLine, _, cut := strings.Cut(head, ", message: "); cut {
		head = statusLine
	}
	code := ojson.GetBytes(payload, "error.type").String()
	if code == "" {
		code = ojson.GetBytes(payload, "error.code").String()
	}
	if len(code) > 48 {
		// Some vendors put a whole sentence in error.code; keep the UI short.
		code = ""
	}
	if code != "" {
		return head + ": " + upstreamMessage + " (" + code + ")"
	}
	return head + ": " + upstreamMessage
}
