package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/samber/lo"
)

// A group reference channel (type 69) is a virtual channel. In its own groups
// it competes like any channel, with its own priority and weight, for the
// models it serves: its model list, or when that is empty every model the
// ordinary channels of its referenced groups serve plus the keys of its model
// mapping. Once selected it resolves to one of those ordinary channels, picked
// by their own priority and weight, which then serves with the reference's
// model mapping, status code mapping, parameter override and header override
// laid over its own. Group reference channels in a referenced group are not
// followed.

// cachedGroupReferences holds the enabled group reference channels.
// InitChannelCache replaces the slice as a whole under channelSyncLock and
// never changes it afterwards, so a reader may keep using the slice it got
// after releasing the lock.
var cachedGroupReferences []*Channel

func (channel *Channel) IsGroupReference() bool {
	return channel != nil && channel.Type == constant.ChannelTypeGroupReference
}

// groupReference is the routing configuration of a group reference channel.
type groupReference struct {
	channel    *Channel
	referenced []string
	models     []string
	mapping    map[string]string
}

func newGroupReference(channel *Channel) groupReference {
	mapping := make(map[string]string)
	if raw := channel.GetModelMapping(); raw != "" && raw != "{}" {
		if err := common.UnmarshalJsonStr(raw, &mapping); err != nil {
			mapping = make(map[string]string)
		}
	}
	return groupReference{
		channel:    channel,
		referenced: channel.GetOtherSettings().ReferenceGroups,
		models:     channel.GetModels(),
		mapping:    mapping,
	}
}

// upstreamModel follows the model mapping chain from model the way the relay
// does, giving the model the referenced groups are asked for.
func (ref groupReference) upstreamModel(model string) string {
	visited := map[string]bool{model: true}
	for {
		next := ref.mapping[model]
		if next == "" || visited[next] {
			return model
		}
		visited[next] = true
		model = next
	}
}

// allowsModel reports whether a request for model may use the reference:
// any model when its model list is empty, otherwise only a listed one.
func (ref groupReference) allowsModel(model string) bool {
	return len(ref.models) == 0 || slices.Contains(ref.models, model)
}

// routes maps each model the reference serves to the model it asks its
// referenced groups for, given the models those groups serve.
func (ref groupReference) routes(available map[string]bool) map[string]string {
	requested := ref.models
	if len(requested) == 0 {
		requested = slices.Collect(maps.Keys(available))
		for model := range ref.mapping {
			if !available[model] {
				requested = append(requested, model)
			}
		}
	}
	routes := make(map[string]string, len(requested))
	for _, model := range requested {
		if upstream := ref.upstreamModel(model); available[upstream] {
			routes[model] = upstream
		}
	}
	return routes
}

// routingLookupNames lists the names the selector tries for model: the model
// itself, then its routing name when that differs.
func routingLookupNames(model string) []string {
	if normalized := ratio_setting.RoutingMatchModelName(model); normalized != "" && normalized != model {
		return []string{model, normalized}
	}
	return []string{model}
}

// cachedCandidates returns the cached ordinary channels of the referenced
// groups that serve a request for model, and the model they serve; it tries
// the routing name of model when nothing serves the exact name. The caller
// holds channelSyncLock.
func (ref groupReference) cachedCandidates(model string) (string, []int) {
	for _, name := range routingLookupNames(model) {
		if !ref.allowsModel(name) {
			continue
		}
		upstream := ref.upstreamModel(name)
		var ids []int
		for _, group := range ref.referenced {
			for _, id := range group2model2channels[group][upstream] {
				if !channelsIDM[id].IsGroupReference() && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
		if len(ids) > 0 {
			return upstream, ids
		}
	}
	return "", nil
}

// databaseCandidates is cachedCandidates read from the ability table.
func (ref groupReference) databaseCandidates(model string) (string, []Ability, error) {
	for _, name := range routingLookupNames(model) {
		abilities, err := ref.databaseCandidatesFor(name)
		if err != nil {
			return "", nil, err
		}
		if len(abilities) > 0 {
			return ref.upstreamModel(name), abilities, nil
		}
	}
	return "", nil, nil
}

// databaseCandidatesFor reads the enabled abilities of the referenced groups
// that serve a request for exactly model, one per channel.
func (ref groupReference) databaseCandidatesFor(model string) ([]Ability, error) {
	if !ref.allowsModel(model) || len(ref.referenced) == 0 {
		return nil, nil
	}
	var abilities []Ability
	err := DB.Where(commonGroupCol+" IN ? and model = ? and enabled = ?", ref.referenced, ref.upstreamModel(model), true).
		Order("priority DESC, weight DESC").Find(&abilities).Error
	if err != nil {
		return nil, err
	}
	return lo.UniqBy(abilities, func(ability Ability) int { return ability.ChannelId }), nil
}

// overlay returns a copy of channel that serves with the reference's model
// mapping, status code mapping, parameter override and header override laid
// over its own; the reference's entries win where both set one.
func (ref groupReference) overlay(channel *Channel) *Channel {
	served := *channel
	served.ModelMapping = mergeJSONObjects(channel.ModelMapping, ref.channel.ModelMapping)
	served.StatusCodeMapping = mergeJSONObjects(channel.StatusCodeMapping, ref.channel.StatusCodeMapping)
	served.HeaderOverride = mergeJSONObjects(channel.HeaderOverride, ref.channel.HeaderOverride)
	served.ParamOverride = mergeParamOverrides(channel.ParamOverride, ref.channel.ParamOverride)
	return &served
}

func parseJSONObject(raw *string) map[string]any {
	object := make(map[string]any)
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return object
	}
	if err := common.UnmarshalJsonStr(*raw, &object); err != nil {
		return make(map[string]any)
	}
	return object
}

// mergeJSONObjects lays the keys of the JSON object layer over those of base.
func mergeJSONObjects(base *string, layer *string) *string {
	layerObject := parseJSONObject(layer)
	if len(layerObject) == 0 {
		return base
	}
	merged := parseJSONObject(base)
	maps.Copy(merged, layerObject)
	encoded, err := common.Marshal(merged)
	if err != nil {
		return base
	}
	return common.GetPointer(string(encoded))
}

// mergeParamOverrides lays the parameter override layer over base. Plain keys
// of layer replace those of base; operations run after those of base. When
// base has operations, the plain keys of layer become set operations at the
// end, because plain keys run before every operation.
func mergeParamOverrides(base *string, layer *string) *string {
	layerObject := parseJSONObject(layer)
	if len(layerObject) == 0 {
		return base
	}
	merged := parseJSONObject(base)
	baseOperations, baseHasOperations := merged["operations"].([]any)
	layerOperations, _ := layerObject["operations"].([]any)
	if !baseHasOperations {
		maps.Copy(merged, layerObject)
	} else {
		operations := slices.Clone(baseOperations)
		for _, key := range slices.Sorted(maps.Keys(layerObject)) {
			if key != "operations" {
				operations = append(operations, map[string]any{"path": key, "mode": "set", "value": layerObject[key]})
			}
		}
		merged["operations"] = append(operations, layerOperations...)
	}
	encoded, err := common.Marshal(merged)
	if err != nil {
		return base
	}
	return common.GetPointer(string(encoded))
}

// enabledGroupReferences returns the enabled group reference channels in any
// of groups, or in every group when groups is nil.
func enabledGroupReferences(groups []string) ([]groupReference, error) {
	var channels []*Channel
	if common.MemoryCacheEnabled {
		channelSyncLock.RLock()
		channels = cachedGroupReferences
		channelSyncLock.RUnlock()
	} else {
		err := DB.Where("type = ? AND status = ?", constant.ChannelTypeGroupReference, common.ChannelStatusEnabled).
			Find(&channels).Error
		if err != nil {
			return nil, err
		}
	}
	references := make([]groupReference, 0, len(channels))
	for _, channel := range channels {
		if groups != nil && !slices.ContainsFunc(channel.GetGroups(), func(group string) bool { return slices.Contains(groups, group) }) {
			continue
		}
		references = append(references, newGroupReference(channel))
	}
	return references, nil
}

// ExpandReferencedGroups returns groups followed by the groups their enabled
// group reference channels reference.
func ExpandReferencedGroups(groups []string) []string {
	references, err := enabledGroupReferences(groups)
	if err != nil || len(references) == 0 {
		return groups
	}
	expanded := slices.Clone(groups)
	for _, ref := range references {
		for _, group := range ref.referenced {
			if !slices.Contains(expanded, group) {
				expanded = append(expanded, group)
			}
		}
	}
	return expanded
}

// referencedGroupAbilities reads the abilities of the groups the references
// reference, enabled ones only when enabledOnly is set.
func referencedGroupAbilities(references []groupReference, enabledOnly bool) ([]Ability, error) {
	var groups []string
	for _, ref := range references {
		for _, group := range ref.referenced {
			if !slices.Contains(groups, group) {
				groups = append(groups, group)
			}
		}
	}
	if len(groups) == 0 {
		return nil, nil
	}
	query := DB.Where(commonGroupCol+" IN ?", groups)
	if enabledOnly {
		query = query.Where("enabled = ?", true)
	}
	var abilities []Ability
	err := query.Find(&abilities).Error
	return abilities, err
}

// appendGroupReferenceRows adds the routes of references to rows. For each
// model a reference serves in one of its groups (limited to groups unless it
// is nil), every source row of a referenced group serving the model it asks
// for is copied with the reference's group and the requested model. A row
// already present for the same group, model and channel is not repeated.
func appendGroupReferenceRows[T any](rows []T, sources []T, abilityOf func(*T) *Ability, references []groupReference, groups []string) []T {
	if len(references) == 0 {
		return rows
	}
	type routeKey struct {
		group     string
		model     string
		channelID int
	}
	present := make(map[routeKey]bool, len(rows))
	for i := range rows {
		ability := abilityOf(&rows[i])
		present[routeKey{ability.Group, ability.Model, ability.ChannelId}] = true
	}
	sourceCount := len(sources)
	for _, ref := range references {
		available := make(map[string]bool)
		sourcesByModel := make(map[string][]int)
		for i := range sourceCount {
			source := abilityOf(&sources[i])
			if slices.Contains(ref.referenced, source.Group) {
				available[source.Model] = true
				sourcesByModel[source.Model] = append(sourcesByModel[source.Model], i)
			}
		}
		routes := ref.routes(available)
		for _, group := range ref.channel.GetGroups() {
			if groups != nil && !slices.Contains(groups, group) {
				continue
			}
			for _, model := range slices.Sorted(maps.Keys(routes)) {
				for _, index := range sourcesByModel[routes[model]] {
					copied := sources[index]
					ability := abilityOf(&copied)
					key := routeKey{group, model, ability.ChannelId}
					if present[key] {
						continue
					}
					present[key] = true
					ability.Group = group
					ability.Model = model
					rows = append(rows, copied)
				}
			}
		}
	}
	return rows
}

// groupReferenceModels returns a row for each model the enabled group
// reference channels in groups serve and each channel serving it, counting
// enabled abilities only when enabledOnly is set.
func groupReferenceModels(groups []string, enabledOnly bool) ([]Ability, error) {
	references, err := enabledGroupReferences(groups)
	if err != nil || len(references) == 0 {
		return nil, err
	}
	sources, err := referencedGroupAbilities(references, enabledOnly)
	if err != nil {
		return nil, err
	}
	return appendGroupReferenceRows(nil, sources, func(row *Ability) *Ability { return row }, references, groups), nil
}

// groupReferenceAbilities returns an ability row for each enabled group
// reference channel in group that serves a request for exactly model, with
// the reference's priority and weight.
func groupReferenceAbilities(group string, model string) ([]Ability, error) {
	references, err := enabledGroupReferences([]string{group})
	if err != nil {
		return nil, err
	}
	var abilities []Ability
	for _, ref := range references {
		candidates, err := ref.databaseCandidatesFor(model)
		if err != nil {
			return nil, err
		}
		if len(candidates) == 0 {
			continue
		}
		abilities = append(abilities, Ability{
			Group:     group,
			Model:     model,
			ChannelId: ref.channel.Id,
			Enabled:   true,
			Priority:  ref.channel.Priority,
			Weight:    uint(ref.channel.GetWeight()),
			Tag:       ref.channel.Tag,
		})
	}
	return abilities, nil
}

// resolveGroupReference picks the channel a selected group reference channel
// serves a request for model with: one of the ordinary channels of its
// referenced groups that passes filters, at retry, laid over with the
// reference's settings. It returns nil when none can serve.
func resolveGroupReference(reference *Channel, model string, retry int, filters []dto.ChannelFilter) (*Channel, error) {
	ref := newGroupReference(reference)
	if common.MemoryCacheEnabled {
		channelSyncLock.RLock()
		defer channelSyncLock.RUnlock()
		return ref.resolveCached(model, retry, filters)
	}
	upstream, candidates, err := ref.databaseCandidates(model)
	if err != nil {
		return nil, err
	}
	candidates, _ = filterAbilitiesByConstraints(candidates, upstream, filters)
	picked, _, ok := pickAbility(candidates, retry)
	if !ok {
		return nil, nil
	}
	channel := Channel{}
	if err := DB.First(&channel, "id = ?", picked.ChannelId).Error; err != nil {
		return nil, err
	}
	return ref.overlay(&channel), nil
}

// resolveCached is resolveGroupReference on the channel cache. The caller
// holds channelSyncLock.
func (ref groupReference) resolveCached(model string, retry int, filters []dto.ChannelFilter) (*Channel, error) {
	upstream, candidates := ref.cachedCandidates(model)
	candidates, _ = filterCandidateIDs(candidates, upstream, filters)
	if len(candidates) == 0 {
		return nil, nil
	}
	channel, _, err := pickCachedChannel(candidates, retry)
	if err != nil || channel == nil {
		return channel, err
	}
	return ref.overlay(channel), nil
}

// ResolvePinnedGroupReference resolves a pinned group reference channel for a
// request for model; other channels are returned as they are.
func ResolvePinnedGroupReference(channel *Channel, model string, retry int, filters []dto.ChannelFilter) (*Channel, error) {
	if !channel.IsGroupReference() {
		return channel, nil
	}
	return resolveGroupReference(channel, model, retry, filters)
}

// GroupReferenceModels returns, sorted, the models the group reference
// channel serves through the enabled channels of its referenced groups.
func GroupReferenceModels(channel *Channel) ([]string, error) {
	ref := newGroupReference(channel)
	abilities, err := referencedGroupAbilities([]groupReference{ref}, true)
	if err != nil {
		return nil, err
	}
	available := make(map[string]bool, len(abilities))
	for _, ability := range abilities {
		available[ability.Model] = true
	}
	return slices.Sorted(maps.Keys(ref.routes(available))), nil
}

// GetGroupModelChannel returns the channel with channelID as group serves
// model with it: the channel itself when it is in the group, laid over with
// the settings of the group reference channel it is reached through
// otherwise. It returns nil when group does not route model to it.
func GetGroupModelChannel(group string, model string, channelID int) *Channel {
	if IsChannelEnabledForGroupModel(group, model, channelID) {
		channel, err := CacheGetChannel(channelID)
		if err != nil || channel.IsGroupReference() {
			return nil
		}
		return channel
	}
	references, err := enabledGroupReferences([]string{group})
	if err != nil {
		return nil
	}
	for _, ref := range references {
		if common.MemoryCacheEnabled {
			channelSyncLock.RLock()
			_, candidates := ref.cachedCandidates(model)
			channel := channelsIDM[channelID]
			current := channelsIDM[ref.channel.Id]
			channelSyncLock.RUnlock()
			if current != nil && current.Status == common.ChannelStatusEnabled && channel != nil && slices.Contains(candidates, channelID) {
				return ref.overlay(channel)
			}
			continue
		}
		_, candidates, err := ref.databaseCandidates(model)
		if err != nil {
			return nil
		}
		if slices.ContainsFunc(candidates, func(ability Ability) bool { return ability.ChannelId == channelID }) {
			channel, err := GetChannelById(channelID, true)
			if err != nil {
				return nil
			}
			return ref.overlay(channel)
		}
	}
	return nil
}
