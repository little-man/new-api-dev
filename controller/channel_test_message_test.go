package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newChannelTestMessageContext(t *testing.T, language string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/api/channel/test/13", nil)
	c.Request.Header.Set("Accept-Language", language)
	return c
}

func channelTestMessageChannel() *model.Channel {
	return &model.Channel{Id: 13, Name: "lxx-test-channel"}
}

func TestChannelTestFailureMessageTransport(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	localErr := errors.New("do request failed")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "#13")
	assert.Contains(t, message, "lxx-test-channel")
	assert.Contains(t, message, "deepseek-v4.1-flash")
	assert.Contains(t, message, "do request failed")
	assert.Contains(t, message, "传输层")
}

func TestChannelTestFailureMessageNotFound(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	localErr := errors.New("status_code=404, Invalid URL (POST /v1/v1/chat/completions)")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeBadResponse, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "/v1/v1/chat/completions")
	assert.Contains(t, message, "建议")
	assert.Contains(t, message, "上游接口不存在")
}

func TestChannelTestFailureMessageAuthEnglish(t *testing.T) {
	c := newChannelTestMessageContext(t, "en")
	localErr := errors.New("status_code=401, invalid api key")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeBadResponse, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "Suggestion")
	assert.Contains(t, message, "channel key")
}

func TestChannelTestFailureMessageRateLimit(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	localErr := errors.New("status_code=429, too many requests")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeBadResponse, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "限流")
}

func TestChannelTestFailureMessageConvert(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-TW")
	localErr := errors.New("not implemented")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewError(localErr, types.ErrorCodeConvertRequestFailed),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "協議轉換失敗")
}

func TestChannelTestFailureMessagePriceKeepsOriginalCopy(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	localErr := errors.New("模型 deepseek-v4.1-flash 的价格未配置")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewError(localErr, types.ErrorCodeModelPriceError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "价格未配置")
	assert.NotContains(t, message, "建议：")
}

func TestChannelTestFailureMessageUnsupportedType(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	result := testResult{localErr: errors.New("Midjourney channel test is not supported")}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "mj_imagine", result)
	assert.Contains(t, message, "暂不支持在线测试")
}

func TestChannelTestFailureMessageUnknownHasNoAdvice(t *testing.T) {
	c := newChannelTestMessageContext(t, "en")
	result := testResult{localErr: errors.New("some random error")}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "gpt-4o-mini", result)
	assert.Contains(t, message, "some random error")
	assert.NotContains(t, message, "Suggestion")
}

const channelTestQuotaRaw = `bad response status code 429, message: Free allocated quota exceeded., body: {"error":{"message":"Free allocated quota exceeded.","type":"insufficient_quota","code":"Free quota exhausted and balance too low, please recharge compute credits.","param":null,"traceid":"206b47338e8f42f693ee4fef1e311105"}} (Free quota exhausted and balance too low, please recharge compute credits.)`

func TestChannelTestFailureMessageUpstreamQuota(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	localErr := errors.New(channelTestQuotaRaw)
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeBadResponse, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash-1017", result)
	assert.Contains(t, message, "bad response status code 429: Free allocated quota exceeded. (insufficient_quota)")
	assert.NotContains(t, message, "traceid")
	assert.NotContains(t, message, `"param":null`)
	assert.Contains(t, message, "充值")
	assert.Contains(t, message, "与本网关的用户/令牌额度无关")
}

func TestChannelTestFailureMessagePlain429KeepsRateLimit(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	localErr := errors.New("bad response status code 429, message: slow down")
	result := testResult{
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeBadResponse, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash-1017", result)
	assert.Contains(t, message, "限流")
	assert.NotContains(t, message, "充值")
}

func TestChannelTestFailureMessageUsesUpstreamModelName(t *testing.T) {
	c := newChannelTestMessageContext(t, "zh-CN")
	resultContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	resultContext.Set("channel_test_model", "deepseek-v4.1-flash-1017")
	localErr := errors.New("status_code=429, too many requests")
	result := testResult{
		context:     resultContext,
		localErr:    localErr,
		newAPIError: types.NewOpenAIError(localErr, types.ErrorCodeBadResponse, http.StatusInternalServerError),
	}
	message := channelTestFailureMessage(c, channelTestMessageChannel(), "deepseek-v4.1-flash", result)
	assert.Contains(t, message, "deepseek-v4.1-flash-1017")
}
