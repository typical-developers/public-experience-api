package jobs

import (
	"strings"

	"github.com/typical-developers/public-experience-api/internal/data"
	"github.com/typical-developers/public-experience-api/internal/oaklands"
)

func formatFlag(flag *oaklands.Flag) *data.OaklandsFlag {
	if flag == nil {
		return nil
	}

	return &data.OaklandsFlag{Name: flag.Name, Default: flag.Default}
}

// formatQuests formats the quests from a content sync so they can be stored.
// Index categories are lowercased to match how index entries are stored.
func formatQuests(quests map[string]oaklands.Quest) map[string]data.OaklandsQuest {
	formatted := make(map[string]data.OaklandsQuest, len(quests))

	for id, quest := range quests {
		tasks := make([]data.OaklandsQuestTask, len(quest.Tasks))
		for i, task := range quest.Tasks {
			entries := make([]data.OaklandsQuestIndexEntry, len(task.IndexEntries))
			for j, entry := range task.IndexEntries {
				entries[j] = data.OaklandsQuestIndexEntry{
					Category: strings.ToLower(entry.Category),
					ID:       entry.ID,
				}
			}

			tasks[i] = data.OaklandsQuestTask{
				ID:           task.ID,
				Text:         task.Text,
				Goal:         task.Goal,
				Kind:         task.Kind,
				Items:        task.Items,
				IndexEntries: entries,
			}
		}

		rewards := make([]data.OaklandsQuestReward, len(quest.Rewards))
		for i, reward := range quest.Rewards {
			rewards[i] = data.OaklandsQuestReward{
				Type:        reward.Type,
				ID:          reward.ID,
				DisplayName: reward.DisplayName,
				Quantity:    data.OaklandsRange(reward.Quantity),
				Image:       reward.Image,
			}
		}

		var cost *data.OaklandsQuestCost
		if quest.Cost != nil {
			cost = &data.OaklandsQuestCost{
				Currency: quest.Cost.Currency,
				Amount:   quest.Cost.Amount,
			}
		}

		formatted[id] = data.OaklandsQuest{
			ID:                  quest.ID,
			Quest:               quest.Quest,
			Variant:             quest.Variant,
			DisplayName:         quest.DisplayName,
			Description:         quest.Description,
			Category:            quest.Category,
			LayoutOrder:         quest.LayoutOrder,
			Repeatable:          quest.Repeatable,
			StartsAutomatically: quest.StartsAutomatically,
			Flag:                formatFlag(quest.Flag),
			Requirements: data.OaklandsQuestRequirements{
				TutorialCompleted: quest.Requirements.TutorialCompleted,
				Quest:             quest.Requirements.Quest,
				ToolTier:          quest.Requirements.ToolTier,
			},
			Cost:    cost,
			Tasks:   tasks,
			Rewards: rewards,
		}
	}

	return formatted
}

// formatTimedQuests formats the timed quest periods from a content sync so they can be stored.
// Index categories are lowercased to match how index entries are stored.
func formatTimedQuests(periods map[string]oaklands.TimedQuestPeriod) map[string]data.OaklandsTimedQuestPeriod {
	formatted := make(map[string]data.OaklandsTimedQuestPeriod, len(periods))

	for id, period := range periods {
		types := make([]data.OaklandsTimedQuestType, len(period.Types))
		for i, questType := range period.Types {
			options := make([]data.OaklandsTimedQuestOption, len(questType.Options))
			for j, option := range questType.Options {
				var category *string
				if option.Category != nil {
					category = new(strings.ToLower(*option.Category))
				}

				options[j] = data.OaklandsTimedQuestOption{
					DisplayName: option.DisplayName,
					Description: option.Description,
					TaskText:    option.TaskText,
					Image:       option.Image,
					Tier:        option.Tier,
					Category:    category,
					Material:    option.Material,
					Goal:        data.OaklandsRange(option.Goal),
					Reward:      data.OaklandsRange(option.Reward),
				}
			}

			types[i] = data.OaklandsTimedQuestType{
				ID:               questType.ID,
				Weight:           questType.Weight,
				Rarity:           questType.Rarity,
				OneOptionPerTier: questType.OneOptionPerTier,
				Options:          options,
			}
		}

		formatted[id] = data.OaklandsTimedQuestPeriod{
			ID:              period.ID,
			Category:        period.Category,
			LayoutOrder:     period.LayoutOrder,
			Flag:            formatFlag(period.Flag),
			Reset:           period.Reset,
			Rounds:          period.Rounds,
			CardsPerRound:   period.CardsPerRound,
			BonusChance:     period.BonusChance,
			BonusMultiplier: period.BonusMultiplier,
			RewardCurrency:  period.RewardCurrency,
			Types:           types,
		}
	}

	return formatted
}
