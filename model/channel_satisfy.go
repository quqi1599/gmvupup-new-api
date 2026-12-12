package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

func IsChannelEnabledForGroupModel(group string, modelName string, channelID int) bool {
	if group == "" || modelName == "" || channelID <= 0 {
		return false
	}
	if !common.MemoryCacheEnabled {
		return isChannelEnabledForGroupModelDB(group, modelName, channelID)
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	if group2model2channels == nil {
		return false
	}

	if isChannelIDInList(group2model2channels[group][modelName], channelID) {
		return true
	}
	normalized := ratio_setting.FormatMatchingModelName(modelName)
	if normalized != "" && normalized != modelName {
		return isChannelIDInList(group2model2channels[group][normalized], channelID)
	}
	return false
}

func IsChannelEnabledForAnyGroupModel(groups []string, modelName string, channelID int) bool {
	if len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		if IsChannelEnabledForGroupModel(g, modelName, channelID) {
			return true
		}
	}
	return false
}

func isChannelEnabledForGroupModelDB(group string, modelName string, channelID int) bool {
	var count int64
	err := DB.Model(&Ability{}).
		Where(commonGroupCol+" = ? and model = ? and channel_id = ? and enabled = ?", group, modelName, channelID, true).
		Count(&count).Error
	if err == nil && count > 0 {
		return true
	}
	normalized := ratio_setting.FormatMatchingModelName(modelName)
	if normalized == "" || normalized == modelName {
		return false
	}
	count = 0
	err = DB.Model(&Ability{}).
		Where(commonGroupCol+" = ? and model = ? and channel_id = ? and enabled = ?", group, normalized, channelID, true).
		Count(&count).Error
	return err == nil && count > 0
}

func isChannelIDInList(list []int, channelID int) bool {
	for _, id := range list {
		if id == channelID {
			return true
		}
	}
	return false
}

// HasModelRouteForGroups checks the catalog only after initial selection found
// no candidate. Ignore transient filters (circuits, endpoint and key exclusions).
// Auto-disabled channels can recover even though their abilities are disabled.
// An empty or stale routing cache alone cannot establish a permanent miss.
func HasModelRouteForGroups(ctx context.Context, groups []string, name string) (bool, error) {
	names := []string{name}
	if normalized := ratio_setting.FormatMatchingModelName(name); normalized != "" && normalized != name {
		names = append(names, normalized)
	}
	var ids []int
	err := DB.WithContext(ctx).Table("abilities").
		Joins("JOIN channels ON channels.id = abilities.channel_id").
		Where("abilities."+commonGroupCol+" IN ? AND abilities.model IN ?", groups, names).
		Where("((channels.status = ? AND abilities.enabled = ?) OR channels.status = ?)",
			common.ChannelStatusEnabled, true, common.ChannelStatusAutoDisabled).
		Limit(1).Pluck("abilities.channel_id", &ids).Error
	return len(ids) != 0, err
}
