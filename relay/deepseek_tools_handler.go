package relay

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
)

// DeepSeekToolsHelper relays the DeepSeek tool APIs under /v1/tools/: the
// body is forwarded and the response is returned unchanged. Search and Fetch
// bill at the routing name's request price with no tokens, like
// /v1/alpha/search; OCR, ASR and TTS bill the pages, seconds or characters
// DeepSeek charges for (see relayDeepSeekUnitTool).
func DeepSeekToolsHelper(c *gin.Context, info *relaycommon.RelayInfo) (newAPIError *types.NewAPIError) {
	info.InitChannelMeta(c)

	switch info.ChannelType {
	case constant.ChannelTypeDeepSeek,
		constant.ChannelTypeNewAPI,
		constant.ChannelTypeSub2API,
		constant.ChannelTypeAdvancedCustom:
	default:
		// Provider plugin channels serve the paths of their relay routes.
		if info.ApiType != constant.APITypeProviderPlugin {
			// Allow retry onto another channel that may support this endpoint.
			return types.NewError(
				fmt.Errorf("channel does not support %s", c.Request.URL.Path),
				types.ErrorCodeInvalidRequest,
			)
		}
	}

	request, ok := info.Request.(*dto.DeepSeekToolsRequest)
	if !ok {
		return types.NewErrorWithStatusCode(
			fmt.Errorf("invalid request type, expected *dto.DeepSeekToolsRequest, got %T", info.Request),
			types.ErrorCodeInvalidRequest,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}

	err := helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}

	var body io.Reader
	if request.Multipart {
		// No effect can change an uploaded file, so the stored body is sent
		// as the client wrote it, boundary included.
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return types.NewError(err, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
		}
		if newAPIError = requestplugin.PassThrough(c, info, nil); newAPIError != nil {
			return newAPIError
		}
		body = common.NewReplayableBodyReader(storage)
	} else {
		jsonData, err := buildAlphaSearchRequestBody(request.RawBody, info.OriginModelName, info.UpstreamModelName)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		if jsonData, newAPIError = requestplugin.Outbound(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				return newAPIErrorFromParamOverride(err)
			}
		}
		if newAPIError = requestplugin.Egress(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		// Overrides and request plugins can change the text, so the
		// characters billed are those of the body sent upstream.
		if info.RelayMode == relayconstant.RelayModeToolsTTS {
			chars := helper.DeepSeekTTSBillingChars(ojson.GetBytes(jsonData, "text").String())
			if limit := billingexpr.MaxUnitQuantity(billingexpr.UnitChars); chars < 1 || chars > limit {
				return types.NewErrorWithStatusCode(fmt.Errorf("text must have 1 to %d billing characters", limit), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			info.UpdateBillingUnit(billingexpr.UnitChars, chars)
		}

		logger.LogDebug(c, "requestBody: %s", jsonData)
		jsonBody, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		defer closer.Close()
		body = jsonBody
	}

	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)

	resp, err := adaptor.DoRequest(c, info, body)
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}

	statusCodeMappingStr := c.GetString("status_code_mapping")
	httpResp, ok := resp.(*http.Response)
	if !ok || httpResp == nil {
		return types.NewOpenAIError(errors.New("invalid http response"), types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		newAPIError = service.RelayErrorHandler(c.Request.Context(), httpResp, false)
		service.ResetStatusCode(newAPIError, statusCodeMappingStr)
		return newAPIError
	}
	switch info.RelayMode {
	case relayconstant.RelayModeToolsOCR, relayconstant.RelayModeToolsASR, relayconstant.RelayModeToolsTTS:
		return relayDeepSeekUnitTool(c, info, httpResp)
	}

	responseBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError, types.ErrOptionWithSkipRetry())
	}
	service.IOCopyBytesGracefully(c, httpResp, responseBody)

	// DeepSeek bills a successful request only when it returns something: a
	// non-empty results array for Search, page content for Fetch. A billable
	// call settles at the routing name's request price; any other response
	// releases the reservation.
	var billable bool
	switch info.RelayMode {
	case relayconstant.RelayModeToolsFetch:
		billable = ojson.GetBytes(responseBody, "content").String() != ""
	default:
		results := ojson.GetBytes(responseBody, "results")
		billable = results.IsArray() && len(results.Array()) > 0
	}
	if !billable {
		if info.Billing != nil {
			info.Billing.Refund(c)
		}
		return nil
	}

	service.PostTextConsumeQuota(c, info, &dto.Usage{}, nil)
	return nil
}

// relayDeepSeekUnitTool streams an OCR, ASR or TTS response to the client and
// settles the quantity DeepSeek bills: the pages OCR read (page_count), the
// seconds of audio ASR heard (duration_ms, a part second rounded up), the
// characters TTS synthesized (estimated from the request text, as TTS reports
// no usage). OCR keeps the connection open with newlines while it reads and
// TTS sends audio as it is made, so every chunk is written at once; OCR and
// ASR results are also kept to read their quantity.
//
// A failed call is free: an OCR error object in a 200 body, a result with no
// quantity, a TTS stream that is empty or that DeepSeek cuts off. A client
// that disconnects is charged the reserved estimate: DeepSeek documents that
// OCR finishes and bills a file it already received, and the result that
// would report the real quantity never arrives.
func relayDeepSeekUnitTool(c *gin.Context, info *relaycommon.RelayInfo, httpResp *http.Response) *types.NewAPIError {
	for name, values := range httpResp.Header {
		if service.ShouldCopyUpstreamHeader(c, name, values) {
			c.Writer.Header().Set(name, values[0])
		}
	}
	c.Writer.WriteHeader(httpResp.StatusCode)

	keepResult := info.RelayMode != relayconstant.RelayModeToolsTTS
	var result bytes.Buffer
	written := 0
	var readErr error
	chunk := make([]byte, 32*1024)
	for {
		n, err := httpResp.Body.Read(chunk)
		if n > 0 {
			written += n
			if keepResult {
				result.Write(chunk[:n])
			}
			if _, writeErr := c.Writer.Write(chunk[:n]); writeErr == nil {
				c.Writer.Flush()
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			readErr = err
			break
		}
	}

	if c.Request.Context().Err() == nil {
		if readErr != nil {
			return types.NewError(readErr, types.ErrorCodeReadResponseBodyFailed, types.ErrOptionWithSkipRetry())
		}
		billable := false
		switch info.RelayMode {
		case relayconstant.RelayModeToolsOCR:
			pages := ojson.GetBytes(result.Bytes(), "page_count").Int()
			if billable = pages > 0 && !ojson.GetBytes(result.Bytes(), "error").Exists(); billable {
				info.UpdateBillingUnit(billingexpr.UnitPages, int(min(pages, math.MaxInt32)))
			}
		case relayconstant.RelayModeToolsASR:
			durationMs := ojson.GetBytes(result.Bytes(), "duration_ms").Int()
			if billable = durationMs > 0; billable {
				seconds := durationMs / 1000
				if durationMs%1000 != 0 {
					seconds++
				}
				info.UpdateBillingUnit(billingexpr.UnitSeconds, int(min(seconds, math.MaxInt32)))
			}
		case relayconstant.RelayModeToolsTTS:
			billable = written > 0
		}
		if !billable {
			if info.Billing != nil {
				info.Billing.Refund(c)
			}
			return nil
		}
	}

	service.PostTextConsumeQuota(c, info, &dto.Usage{}, nil)
	return nil
}
