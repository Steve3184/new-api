package relay

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relay/channel/nvidianim"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func NvidiaNIMHelper(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	info.InitChannelMeta(c)
	if err := helper.ModelMappedHelper(c, info, nil); err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}
	adaptor := &nvidianim.Adaptor{}
	adaptor.Init(info)
	payload, err := nvidianim.Payload(c, info)
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	data, err := common.Marshal(payload)
	if err != nil {
		return types.NewError(err, types.ErrorCodeJsonMarshalFailed, types.ErrOptionWithSkipRetry())
	}
	data, apiErr := requestplugin.Outbound(c, info, data)
	if apiErr != nil {
		return apiErr
	}
	if len(info.ParamOverride) > 0 {
		data, err = relaycommon.ApplyParamOverrideWithRelayInfo(data, info)
		if err != nil {
			return newAPIErrorFromParamOverride(err)
		}
	}
	if apiErr = requestplugin.Egress(c, info, data); apiErr != nil {
		return apiErr
	}
	body, closer, err := relaycommon.NewOutboundJSONBody(data)
	if err != nil {
		return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	defer closer.Close()
	raw, err := adaptor.DoRequest(c, info, body)
	if err != nil {
		var invalid *nvidianim.InputError
		if errors.As(err, &invalid) {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusBadGateway)
	}
	resp, ok := raw.(*http.Response)
	if !ok || resp == nil || resp.Body == nil {
		return types.NewOpenAIError(errors.New("empty NVIDIA NIM response"), types.ErrorCodeBadResponse, http.StatusBadGateway)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr = service.RelayErrorHandler(c.Request.Context(), resp, false)
	} else {
		var usage any
		usage, apiErr = adaptor.DoResponse(c, resp, info)
		if apiErr == nil {
			service.PostTextConsumeQuota(c, info, usage.(*dto.Usage), nil)
			return nil
		}
	}
	service.ResetStatusCode(apiErr, c.GetString("status_code_mapping"))
	return apiErr
}
