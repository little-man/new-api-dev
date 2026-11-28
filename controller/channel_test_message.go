package controller

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

var channelTestStatusCodePattern = regexp.MustCompile(`status_code=(\d{3})`)

// channelTestFailureMessage renders an actionable channel-test failure for the
// admin UI. The raw upstream/local error is preserved verbatim; a localized
// suggestion is appended only when the failure class is recognized. Response
// fields and error codes are left unchanged.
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
		"Error": raw,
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
