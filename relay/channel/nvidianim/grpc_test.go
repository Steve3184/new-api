package nvidianim

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relay/channel/nvidianim/rpc"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestNvidiaNIMSpeechBridge(t *testing.T) {
	// Exercise both directions on an in-memory gRPC connection. A server
	// consuming a large file may start replying before the last chunk arrives.
	listener := bufconn.Listen(64 << 10)
	audio := bytes.Repeat([]byte{0x20, 0x01}, 48000)
	server := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		method, _ := grpc.MethodFromServerStream(stream)
		switch method {
		case streamingRecognize:
			var first rpc.StreamRequest
			if err := stream.RecvMsg(&first); err != nil {
				return err
			}
			config := first.GetStreamingConfig().GetConfig()
			assert.Equal(t, "zh-CN", config.GetLanguageCode())
			assert.EqualValues(t, 16000, config.GetSampleRateHertz())
			var samples bytes.Buffer
			for {
				var req rpc.StreamRequest
				err := stream.RecvMsg(&req)
				if err == io.EOF {
					break
				}
				if err != nil {
					return err
				}
				samples.Write(req.GetAudioContent())
			}
			assert.Equal(t, audio, samples.Bytes())
			return stream.SendMsg(&rpc.Recognition{Results: []*rpc.Recognition_Result{{Alternatives: []*rpc.Recognition_Result_Alternative{{Transcript: "你好"}}}}})
		case bnr:
			for {
				var req rpc.Audio
				err := stream.RecvMsg(&req)
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return err
				}
				if err = stream.SendMsg(&req); err != nil {
					return err
				}
			}
		default:
			return io.ErrUnexpectedEOF
		}
	}))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	for _, tc := range []struct {
		model       string
		rate        uint32
		contentType string
	}{
		{"nvidia/nemotron-asr-streaming", 16000, "application/json"},
		{"nvidia/bnr", 48000, "audio/wav"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			wav := pcmWAV(audio, tc.rate)
			var b bytes.Buffer
			w := multipart.NewWriter(&b)
			part, err := w.CreateFormFile("file", "audio.wav")
			require.NoError(t, err)
			_, err = part.Write(wav)
			require.NoError(t, err)
			require.NoError(t, w.Close())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/", &b)
			c.Request.Header.Set("Content-Type", w.FormDataContentType())
			t.Cleanup(func() { common.CleanupBodyStorage(c) })
			data, typ, err := invoke(t.Context(), conn, functions[tc.model], c, &relaycommon.RelayInfo{}, strings.NewReader(`{"language":"zh-CN"}`))
			require.NoError(t, err)
			assert.Equal(t, tc.contentType, typ)
			if typ == "audio/wav" {
				assert.Equal(t, wav, data)
			} else {
				assert.JSONEq(t, `{"text":"你好"}`, string(data))
			}
		})
	}
	_, err = wavPCM(pcmWAV(audio, 48000), 16000)
	assert.Error(t, err)
	_, err = wavPCM(pcmWAV(audio, 16000)[:48], 16000)
	assert.Error(t, err)
}
