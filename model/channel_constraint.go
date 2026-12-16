package model

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

var filterEvalOrder = []dto.ChannelFilterKind{
	dto.FilterRequestPath,
	dto.FilterTaskPluginEndpoint,
	dto.FilterTaskPluginIdentity,
	dto.FilterResponsesWebSocket,
	dto.FilterClaudeCodeClient,
}

// ChannelSatisfiesFilters reports whether ch passes every filter.
// On false, it returns the first violated filter in filterEvalOrder for error
// attribution.
func ChannelSatisfiesFilters(ch *Channel, modelName string, filters []dto.ChannelFilter) (bool, dto.ChannelFilterKind) {
	if ch == nil {
		return false, ""
	}
	for _, kind := range filterEvalOrder {
		for _, filter := range filters {
			if filter.Kind != kind {
				continue
			}
			if !channelMatchesFilter(ch, modelName, filter) {
				return false, kind
			}
		}
	}
	return true, ""
}

// filterCandidateIDs applies filters to a cached candidate id list.
// Caller must hold channelSyncLock (read lock). The input slice is never mutated.
// A missing id in channelsIDM is kept for request_path (downstream consistency
// error) and dropped for the other filters.
func filterCandidateIDs(ids []int, modelName string, filters []dto.ChannelFilter) (kept []int, emptiedBy dto.ChannelFilterKind) {
	if len(ids) == 0 {
		return ids, ""
	}
	kept = ids
	// A group reference channel stands for the channels it reuses: it stays a
	// candidate while one of them passes every filter. The cache may have
	// dropped them since it last listed the reference, so this runs without
	// filters too.
	if slices.ContainsFunc(ids, func(id int) bool { return channelsIDM[id].IsGroupReference() }) {
		kept = slices.DeleteFunc(slices.Clone(ids), func(id int) bool {
			reference := channelsIDM[id]
			if !reference.IsGroupReference() {
				return false
			}
			upstream, candidates := newGroupReference(reference).cachedCandidates(modelName)
			passing, _ := filterCandidateIDs(candidates, upstream, filters)
			return len(passing) == 0
		})
	}
	for _, kind := range filterEvalOrder {
		kindFilters := filtersByKind(filters, kind)
		if len(kindFilters) == 0 {
			continue
		}
		next := make([]int, 0, len(kept))
		for _, id := range kept {
			channel, exists := channelsIDM[id]
			if candidatePassesKindFilters(channel, exists, modelName, kind, kindFilters) {
				next = append(next, id)
			}
		}
		if len(kept) > 0 && len(next) == 0 {
			return next, kind
		}
		kept = next
	}
	return kept, ""
}

// ChannelFilterEmptiedBy reports which filter kind rejected every candidate for
// group+model, or "" when the set was already empty, no filter applies, or no
// single kind is responsible. A caller that received no channel uses it to
// explain the rejection instead of reporting a generic "no available channel".
func ChannelFilterEmptiedBy(group, modelName string, filters []dto.ChannelFilter) dto.ChannelFilterKind {
	if len(filters) == 0 || modelName == "" {
		return ""
	}
	if common.MemoryCacheEnabled {
		channelSyncLock.RLock()
		defer channelSyncLock.RUnlock()
		ids := group2model2channels[group][modelName]
		if len(ids) == 0 {
			if normalized := ratio_setting.RoutingMatchModelName(modelName); normalized != "" && normalized != modelName {
				ids = group2model2channels[group][normalized]
			}
		}
		if len(ids) == 0 {
			return ""
		}
		_, emptiedBy := filterCandidateIDs(ids, modelName, filters)
		return emptiedBy
	}
	abilities, err := abilitiesForModel(group, modelName)
	if err != nil || len(abilities) == 0 {
		return ""
	}
	_, emptiedBy := filterAbilitiesByConstraints(abilities, modelName, filters)
	return emptiedBy
}

func filtersByKind(filters []dto.ChannelFilter, kind dto.ChannelFilterKind) []dto.ChannelFilter {
	var matched []dto.ChannelFilter
	for _, filter := range filters {
		if filter.Kind == kind {
			matched = append(matched, filter)
		}
	}
	return matched
}

func candidatePassesKindFilters(ch *Channel, exists bool, modelName string, kind dto.ChannelFilterKind, filters []dto.ChannelFilter) bool {
	if kind == dto.FilterRequestPath && !exists {
		return true
	}
	if !exists || ch == nil {
		return false
	}
	if ch.IsGroupReference() {
		// Checked against the channels it reuses beforehand.
		return true
	}
	for _, filter := range filters {
		if !channelMatchesFilter(ch, modelName, filter) {
			return false
		}
	}
	return true
}

func channelMatchesFilter(ch *Channel, modelName string, filter dto.ChannelFilter) bool {
	switch filter.Kind {
	case dto.FilterRequestPath:
		if filter.RequestPath == "" {
			return true
		}
		if strings.HasPrefix(filter.RequestPath, "/v1/ai/") {
			return ch.Type == constant.ChannelTypeNovelAI
		}
		if ch.Type == constant.ChannelTypeNovelAI {
			return filter.RequestPath == "/v1/images/generations"
		}
		if ch.Type == constant.ChannelTypeNvidiaNIM {
			return common.NvidiaNIMSupportsPath(ch.NvidiaNIMModel(modelName), filter.RequestPath)
		}
		if relayconstant.IsNvidiaNIMPath(filter.RequestPath) {
			return false
		}
		// Apart from NVIDIA, only TypeSafe accepts System One.
		if ch.Type == constant.ChannelTypeTypeSafe || filter.RequestPath == "/v1/systemone" {
			return ch.Type == constant.ChannelTypeTypeSafe && filter.RequestPath == "/v1/systemone"
		}
		if !constant.IsAdvancedCustomChannel(ch.Type) {
			return true
		}
		config := ch.GetOtherSettings().AdvancedCustom
		return config != nil && config.SupportsPathForModel(filter.RequestPath, modelName)
	case dto.FilterTaskPluginIdentity:
		if filter.TaskPluginKey == "" {
			return ch.Type != constant.ChannelTypeTaskPlugin || providerChannelServes(ch, filter.RequestPath, modelName)
		}
		if ch.Type == constant.ChannelTypeTaskPlugin || ch.Type == constant.ChannelTypeNewAPI {
			// A New API channel serves every plugin it is extended with; the
			// pinned plugin or any shared-model candidate may execute there.
			setting := ch.GetSetting()
			return setting.BindsTaskPlugin(filter.TaskPluginKey) || slices.ContainsFunc(filter.TaskPluginKeys, setting.BindsTaskPlugin)
		}
		return slices.Contains(filter.TaskPluginChannelTypes, ch.Type)
	case dto.FilterTaskPluginEndpoint:
		pluginChannel := slices.Contains(filter.TaskPluginChannelTypes, ch.Type)
		if ch.Type == constant.ChannelTypeTaskPlugin || ch.Type == constant.ChannelTypeNewAPI {
			pluginChannel = slices.ContainsFunc(filter.TaskPluginKeys, ch.GetSetting().BindsTaskPlugin)
		}
		relayChannel := ch.Type != constant.ChannelTypeTaskPlugin || providerChannelServes(ch, filter.RequestPath, modelName)
		if filter.TaskPluginRelayOnly {
			return relayChannel && !pluginChannel
		}
		// Ordinary channels and matching plugin channels compete using the same
		// group, priority, weight, affinity, and pin rules. Unrelated type-61
		// plugins cannot execute this endpoint unless their relay routes do.
		return relayChannel || pluginChannel
	case dto.FilterResponsesWebSocket:
		if !ch.GetSetting().ResponsesWebSocketEnabled {
			return false
		}
		switch ch.Type {
		case constant.ChannelTypeOpenAI, constant.ChannelTypeAzure, constant.ChannelTypeCodex, constant.ChannelTypeSub2API, constant.ChannelTypeNewAPI:
			return true
		case constant.ChannelTypeAdvancedCustom:
			// The session forwards native Responses events without protocol
			// conversion, so only a converter-free /v1/responses route qualifies.
			route, ok := ch.GetOtherSettings().AdvancedCustom.MatchPathForModel("/v1/responses", modelName)
			return ok && route.IsNative()
		case constant.ChannelTypeTaskPlugin:
			// The same rule on the relay routes of the channel's plugin.
			plugin, ok := jsplugin.DefaultRegistry.Get(ch.GetSetting().TaskPluginKey)
			return ok && plugin.Meta.ChannelServesResponsesWebSocket(ch.GetOtherSettings().PluginRoutes, modelName)
		default:
			return false
		}
	case dto.FilterClaudeCodeClient:
		// Channels that do not opt in accept every client.
		if !ch.GetOtherSettings().ClaudeCodeOnly {
			return true
		}
		return filter.ClaudeCodeClient
	default:
		return true
	}
}

// providerChannelServes reports a task plugin channel whose plugin relays
// requestPath for modelName through its relay routes, as an Advanced Custom
// channel with those routes would.
func providerChannelServes(ch *Channel, requestPath, modelName string) bool {
	if ch.Type != constant.ChannelTypeTaskPlugin || requestPath == "" {
		return false
	}
	plugin, ok := jsplugin.DefaultRegistry.Get(ch.GetSetting().TaskPluginKey)
	if !ok || !plugin.Meta.HasProviderPart() {
		return false
	}
	_, ok = plugin.Meta.ChannelRelayRoute(ch.GetOtherSettings().PluginRoutes, requestPath, modelName)
	return ok
}

// NvidiaNIMModel resolves aliases for endpoint selection. The relay checks
// mappings again, including cycle detection, before any upstream request.
func (ch *Channel) NvidiaNIMModel(model string) string {
	mapping := ch.GetModelMapping()
	if mapping != "" && mapping != "{}" {
		var names map[string]string
		if common.UnmarshalJsonStr(mapping, &names) == nil {
			for range len(names) {
				next := names[model]
				if next == "" {
					break
				}
				model = next
			}
		}
	}
	name, _ := common.NvidiaNIMEndpoint(model)
	return name
}
