//go:build unit

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// geminiAbortingStreamBody 先吐出 data，读完后返回 abortErr；onAbort 用于模拟客户端断开时请求 context 被取消。
type geminiAbortingStreamBody struct {
	data     *bytes.Reader
	abortErr error
	onAbort  func()
}

func (b *geminiAbortingStreamBody) Read(p []byte) (int, error) {
	n, err := b.data.Read(p)
	if err == io.EOF {
		if b.onAbort != nil {
			b.onAbort()
		}
		return n, b.abortErr
	}
	return n, err
}

func (b *geminiAbortingStreamBody) Close() error { return nil }

const (
	geminiAbortTextChunk  = `data: {"candidates":[{"content":{"parts":[{"text":"hello"}],"role":"model"}}]}` + "\n\n"
	geminiAbortFinalChunk = `data: {"candidates":[{"content":{"parts":[{"text":" world"}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}` + "\n\n"
	geminiAbortImageChunk = `data: {"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"aGVsbG8="}}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":1290,"totalTokenCount":1300}}` + "\n\n"
	geminiAbortUsageChunk = `data: {"candidates":[{"content":{"parts":[{"text":"drawing"}],"role":"model"}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":2,"totalTokenCount":12}}` + "\n\n"
)

// newGeminiAbortingStreamService 返回的上游流在吐完 sse 后中断；clientGone=true 时中断伴随请求 context 取消。
func newGeminiAbortingStreamService(t *testing.T, path string, reqBody []byte, sse string, clientGone bool) (*GeminiMessagesCompatService, *gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	reqCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Request = httptest.NewRequest(http.MethodPost, path, bytes.NewReader(reqBody)).WithContext(reqCtx)

	body := &geminiAbortingStreamBody{data: bytes.NewReader([]byte(sse)), abortErr: io.ErrUnexpectedEOF}
	if clientGone {
		body.abortErr = context.Canceled
		body.onAbort = cancel
	}
	svc, httpStub := newGeminiVertexAPIKeyTestService()
	httpStub.response = &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       body,
	}
	return svc, c, rec
}

func TestGeminiForwardNative_ClientDisconnectAfterFinalChunkBillsCollectedUsage(t *testing.T) {
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-flash-preview:streamGenerateContent", reqBody, geminiAbortTextChunk+geminiAbortFinalChunk, true)

	result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-flash-preview", "streamGenerateContent", true, reqBody)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.ClientDisconnect)
	require.Equal(t, 10, result.Usage.InputTokens)
	require.Equal(t, 5, result.Usage.OutputTokens)
	require.Zero(t, result.ImageCount)
}

func TestGeminiForwardNative_ClientDisconnectWithoutUsageStaysUnbilled(t *testing.T) {
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-flash-preview:streamGenerateContent", reqBody, geminiAbortTextChunk, true)

	result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-flash-preview", "streamGenerateContent", true, reqBody)
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, result)
}

func TestGeminiForwardNative_UpstreamReadErrorWithLiveClientStaysError(t *testing.T) {
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-flash-preview:streamGenerateContent", reqBody, geminiAbortTextChunk+geminiAbortFinalChunk, false)

	result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-flash-preview", "streamGenerateContent", true, reqBody)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NotNil(t, result)
	require.False(t, result.ClientDisconnect)
	require.Equal(t, ClaudeUsage{InputTokens: 10, OutputTokens: 5}, result.Usage)
}

func TestGeminiForwardNative_ClientDisconnectBillsOnlyDeliveredImages(t *testing.T) {
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw a cat"}]}]}`)

	t.Run("image delivered before disconnect", func(t *testing.T) {
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-pro-image:streamGenerateContent", reqBody, geminiAbortImageChunk, true)
		result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-pro-image", "streamGenerateContent", true, reqBody)
		require.NoError(t, err)
		require.True(t, result.ClientDisconnect)
		require.Equal(t, 1, result.ImageCount)
	})

	t.Run("disconnect before the image arrives", func(t *testing.T) {
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-pro-image:streamGenerateContent", reqBody, geminiAbortUsageChunk, true)
		result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-pro-image", "streamGenerateContent", true, reqBody)
		require.NoError(t, err)
		require.True(t, result.ClientDisconnect)
		require.Zero(t, result.ImageCount)
		require.Equal(t, 2, result.Usage.OutputTokens)
	})
}

func TestGeminiCompatForward_ClientDisconnectAfterFinalChunkBillsCollectedUsage(t *testing.T) {
	reqBody := []byte(`{"model":"gemini-3-flash-preview","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)

	t.Run("client gone", func(t *testing.T) {
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1/messages", reqBody, geminiAbortTextChunk+geminiAbortFinalChunk, true)
		result, err := svc.Forward(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
		require.NoError(t, err)
		require.True(t, result.ClientDisconnect)
		require.Equal(t, 10, result.Usage.InputTokens)
		require.Equal(t, 5, result.Usage.OutputTokens)
	})

	t.Run("upstream read error with live client", func(t *testing.T) {
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1/messages", reqBody, geminiAbortTextChunk+geminiAbortFinalChunk, false)
		result, err := svc.Forward(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		require.NotNil(t, result)
		require.False(t, result.ClientDisconnect)
		require.Equal(t, ClaudeUsage{InputTokens: 10, OutputTokens: 5}, result.Usage)
	})
}

func TestGeminiForwardAsChatCompletions_ClientDisconnectAfterFinalChunkBillsCollectedUsage(t *testing.T) {
	reqBody := []byte(`{"model":"gemini-3-flash-preview","stream":true,"messages":[{"role":"user","content":"hi"}]}`)

	t.Run("client gone", func(t *testing.T) {
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1/chat/completions", reqBody, geminiAbortTextChunk+geminiAbortFinalChunk, true)
		result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
		require.NoError(t, err)
		require.True(t, result.ClientDisconnect)
		require.Equal(t, 10, result.Usage.InputTokens)
		require.Equal(t, 5, result.Usage.OutputTokens)
	})

	t.Run("client gone before usage", func(t *testing.T) {
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1/chat/completions", reqBody, geminiAbortTextChunk, true)
		result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, result)
	})
}

func TestGeminiForwardNative_ClientDisconnectAfterFinishKeepsImageFallback(t *testing.T) {
	// 结束分片已到达但图片不以 inlineData 回吐时，断开与正常完成同口径按模型名兜底。
	finishWithoutInline := `data: {"candidates":[{"content":{"parts":[{"fileData":{"mimeType":"image/png","fileUri":"gs://bucket/cat.png"}}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":1290,"totalTokenCount":1300}}` + "\n\n"
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw a cat"}]}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-pro-image:streamGenerateContent", reqBody, finishWithoutInline, true)

	result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-pro-image", "streamGenerateContent", true, reqBody)
	require.NoError(t, err)
	require.True(t, result.ClientDisconnect)
	require.Equal(t, 1, result.ImageCount)
}

func TestGeminiForwardNative_ClientDisconnectIgnoresTruncatedTrailingLine(t *testing.T) {
	complete := `data: {"candidates":[{"content":{"parts":[{"text":"hello"}],"role":"model"}}],"usageMetadata":{"promptTokenCount":1000,"candidatesTokenCount":300,"totalTokenCount":1300}}` + "\n\n"
	truncated := `data: {"candidates":[{"content":{"parts":[{"text":" more"}],"role":"model"}}],"usageMetadata":{`
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1beta/models/gemini-3-flash-preview:streamGenerateContent", reqBody, complete+truncated, true)

	result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-flash-preview", "streamGenerateContent", true, reqBody)
	require.NoError(t, err)
	require.True(t, result.ClientDisconnect)
	require.Equal(t, 1000, result.Usage.InputTokens)
	require.Equal(t, 300, result.Usage.OutputTokens)
}

func TestGeminiForwardAsChatCompletions_ClientDisconnectImageCount(t *testing.T) {
	t.Run("disconnect before finish bills no image", func(t *testing.T) {
		reqBody := []byte(`{"model":"gemini-3-pro-image","stream":true,"messages":[{"role":"user","content":"draw a cat"}]}`)
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1/chat/completions", reqBody, geminiAbortUsageChunk, true)
		result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
		require.NoError(t, err)
		require.True(t, result.ClientDisconnect)
		require.Zero(t, result.ImageCount)
		require.Equal(t, 2, result.Usage.OutputTokens)
	})

	t.Run("disconnect after finish keeps completed-request image count", func(t *testing.T) {
		reqBody := []byte(`{"model":"gemini-3-pro-image","stream":true,"messages":[{"role":"user","content":"draw a cat"}]}`)
		svc, c, _ := newGeminiAbortingStreamService(t, "/v1/chat/completions", reqBody, geminiAbortImageChunk, true)
		result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
		require.NoError(t, err)
		require.True(t, result.ClientDisconnect)
		require.Equal(t, 1, result.ImageCount)
	})
}

// geminiFailingResponseWriter 模拟客户端已断开：所有写入失败。
type geminiFailingResponseWriter struct {
	header http.Header
}

func (w *geminiFailingResponseWriter) Header() http.Header       { return w.header }
func (w *geminiFailingResponseWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (w *geminiFailingResponseWriter) WriteHeader(int)           {}
func (w *geminiFailingResponseWriter) Flush()                    {}

func TestGeminiForwardAsChatCompletions_WriteFailureOnImageModelBillsNoImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reqBody := []byte(`{"model":"gemini-3-pro-image","stream":true,"messages":[{"role":"user","content":"draw a cat"}]}`)
	c, _ := gin.CreateTestContext(&geminiFailingResponseWriter{header: http.Header{}})
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(reqBody))
	svc, httpStub := newGeminiVertexAPIKeyTestService()
	httpStub.response = &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(bytes.NewReader([]byte(geminiAbortUsageChunk))),
	}

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
	require.NoError(t, err)
	require.True(t, result.ClientDisconnect)
	require.Zero(t, result.ImageCount)
}

func TestGeminiCompatForward_ClientDisconnectBeforeFinishBillsNoImage(t *testing.T) {
	inlineWithoutFinish := `data: {"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"aGVsbG8="}}],"role":"model"}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":1290,"totalTokenCount":1300}}` + "\n\n"
	reqBody := []byte(`{"model":"gemini-3-pro-image","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"draw a cat"}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1/messages", reqBody, inlineWithoutFinish, true)

	result, err := svc.Forward(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
	require.NoError(t, err)
	require.True(t, result.ClientDisconnect)
	require.Zero(t, result.ImageCount)
	require.Equal(t, 1290, result.Usage.OutputTokens)
}

func TestGeminiForwardAsChatCompletions_ClientDisconnectIgnoresCompleteJSONResidual(t *testing.T) {
	// A syntactically valid trailing JSON is still an uncommitted line when the
	// read terminates with cancellation, and must not overwrite prior usage.
	trailing := strings.TrimRight(geminiAbortFinalChunk, "\n")
	reqBody := []byte(`{"model":"gemini-3-flash-preview","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	svc, c, _ := newGeminiAbortingStreamService(t, "/v1/chat/completions", reqBody, geminiAbortUsageChunk+trailing, true)
	result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
	require.NoError(t, err)
	require.True(t, result.ClientDisconnect)
	require.Equal(t, 2, result.Usage.OutputTokens)
}

func TestGeminiForwardNative_WriteFailureDoesNotCountUndeliveredImage(t *testing.T) {
	reqBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw"}]}]}`)
	for _, withUsage := range []bool{false, true} {
		t.Run(fmt.Sprint(withUsage), func(t *testing.T) {
			c, _ := gin.CreateTestContext(&geminiFailingResponseWriter{header: http.Header{}})
			c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini-3-pro-image:streamGenerateContent", bytes.NewReader(reqBody))
			chunk := `data: {"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"aGVsbG8="}}]}}]}` + "\n\n"
			if withUsage {
				chunk = geminiAbortImageChunk
			}
			svc, stub := newGeminiVertexAPIKeyTestService()
			stub.response = &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(chunk))}
			result, err := svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-pro-image", "streamGenerateContent", true, reqBody)
			if !withUsage {
				require.ErrorIs(t, err, io.ErrClosedPipe)
				require.Nil(t, result)
				return
			}
			require.NoError(t, err)
			require.True(t, result.ClientDisconnect)
			require.Zero(t, result.ImageCount)
			require.Equal(t, 1290, result.Usage.OutputTokens)
		})
	}
}

// An upstream read error is not a client cancellation. Preserve only complete
// usage frames and never infer image delivery or retry a committed response.
func TestGeminiChatReadErrorKeepsOnlyCompleteUsage(t *testing.T) {
	body := []byte(`{"model":"gemini-3-flash-preview","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	for _, tc := range []struct {
		name, stream string
		want         *ClaudeUsage
	}{
		{"incomplete tail", geminiAbortUsageChunk + `data: {"usageMetadata":{"promptTokenCount":999}}`, &ClaudeUsage{InputTokens: 10, OutputTokens: 2}},
		{"cache only", "data: {\"usageMetadata\":{\"promptTokenCount\":17,\"cachedContentTokenCount\":17}}\n\n", &ClaudeUsage{CacheReadInputTokens: 17}},
		{"no usage", geminiAbortTextChunk, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, c, _ := newGeminiAbortingStreamService(t, "/v1/chat/completions", body, tc.stream, false)
			got, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), body)
			require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			var failover *UpstreamFailoverError
			require.False(t, errors.As(err, &failover))
			if tc.want == nil {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.False(t, got.ClientDisconnect)
			require.Equal(t, *tc.want, got.Usage)
			require.Zero(t, got.ImageCount)
		})
	}
}

func TestGeminiCollectReadErrorDiscardsResidual(t *testing.T) {
	stream := geminiAbortUsageChunk + `data: {"usageMetadata":{"promptTokenCount":999}}`
	body := &geminiAbortingStreamBody{data: bytes.NewReader([]byte(stream)), abortErr: io.ErrUnexpectedEOF}
	_, usage, err := collectGeminiSSE(nil, body, false)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.Equal(t, &ClaudeUsage{InputTokens: 10, OutputTokens: 2}, usage)
}
