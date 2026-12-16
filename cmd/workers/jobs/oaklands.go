package jobs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/luckfire/goblox/opencloud"
	"github.com/redis/go-redis/v9"
	"github.com/typical-developers/public-experience-api/internal/config"
	"github.com/typical-developers/public-experience-api/internal/data"
	"github.com/typical-developers/public-experience-api/internal/oaklands"
	"github.com/typical-developers/public-experience-api/internal/scripts"
	"go.uber.org/zap"
)

type OaklandsCronJobs struct {
	opencloud *opencloud.Client
	store     *data.OaklandsStore
}

type OaklandsCronJobsOpts struct {
	Handler         *Handler
	OpencloudClient *opencloud.Client
	Redis           *redis.Client
}

func NewOaklandsCronJobs(opts *OaklandsCronJobsOpts) {
	c := &OaklandsCronJobs{
		opencloud: opts.OpencloudClient,
		store:     data.NewOaklandsStore(opts.Redis),
	}

	jobs := []Job{
		{
			Spec: "*/5 * * * *",
			Config: JobConfig{
				Enabled: true,
				Retry: &RetryConfig{
					RetryAttempts: 3,
					RetryDelay:    time.Duration(5 * time.Second),
				},
			},
			JobFunc: c.GetConfig,
		},
		{
			Spec: "*/1 * * * *",
			Config: JobConfig{
				Enabled: true,
				Retry: &RetryConfig{
					RetryAttempts: 3,
					RetryDelay:    time.Duration(5 * time.Second),
				},
			},
			JobFunc: c.CheckForUpdates,
		},
		{
			Spec: "0 4,16 * * *",
			Config: JobConfig{
				Enabled: true,
				Retry: &RetryConfig{
					RetryAttempts: 3,
					RetryDelay:    time.Duration(5 * time.Second),
				},
			},
			JobFunc: c.RefreshClassicShop,
		},
		{
			// The daily material buffs reset at 12AM Eastern.
			// Instead of running at 4AM/5AM UTC, just force it to the timezone.
			Spec: "CRON_TZ=America/New_York 0 0 * * *",
			Config: JobConfig{
				Enabled: true,
				Retry: &RetryConfig{
					RetryAttempts: 3,
					RetryDelay:    time.Duration(5 * time.Second),
				},
			},
			JobFunc: c.RefreshDailyMaterialBuffs,
		},
	}

	opts.Handler.AddJobs(jobs...)
}

// GetConfig will fetch for update config values from Oaklands.
// This happenes every 5 minutes.
func (c *OaklandsCronJobs) GetConfig(ctx context.Context) {
	config, err := oaklands.GetConfig(ctx, c.opencloud)
	if err != nil {
		zap.L().Error(err.Error())
		return
	}

	if err := c.store.Config.Set(ctx, data.OaklandsConfig{
		NewsletterOverride: config.NewsletterOverride,
		HiddenNewsletters:  config.HiddenNewsletters,
		Flags:              config.Flags,
	}); err != nil {
		zap.L().Error(err.Error())
		return
	}

	zap.L().Info("success",
		zap.String("job", "GetConfig"),
	)
}

// getRecentPublishedVersion will get the most recent place version that can be fetched from.
// Versions that are flagged dead are skipped, so this falls back to the last alive version.
func (c *OaklandsCronJobs) getRecentPublishedVersion(ctx context.Context) (*opencloud.AssetVersion, error) {
	opts := opencloud.Options{
		MaxPageSize: new(50),
	}

	var version *opencloud.AssetVersion
	for {
		versions, resp, err := c.opencloud.Assets.GetAssetVersions(ctx, oaklands.LuauExecutionPlaceID, &opts)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("http status returned %s", resp.Status)
		}

		for _, assetVersion := range versions.AssetVersions {
			if !config.C.Oaklands.AlwaysExecuteInLatest && !assetVersion.Published {
				continue
			}

			id := assetVersion.Path[strings.LastIndex(assetVersion.Path, "/")+1:]
			if dead, err := c.store.DeadVersions.Get(ctx, fmt.Sprintf("%s:%s", oaklands.LuauExecutionPlaceID, id)); err == nil && dead {
				continue
			}

			version = &assetVersion
			break
		}
		if version != nil {
			break
		}

		if versions.NextPageToken == "" {
			return nil, errors.New("no place version available to fetch from")
		}

		opts.PageToken = &versions.NextPageToken
	}

	return version, nil
}

// CheckForUpdates will run an API check to see if Oaklands has been updated.
// If it has been, it will fetch for new data and update ephemeral storage.
// This happenes every 5 minutes.
func (c *OaklandsCronJobs) CheckForUpdates(ctx context.Context) {
	now := time.Now()

	versionDetails, err := c.getRecentPublishedVersion(ctx)
	if err != nil {
		panic(err)
	}

	version := versionDetails.Path[strings.LastIndex(versionDetails.Path, "/")+1:]
	lastVersion, err := c.store.Version.Get(ctx)
	if err != nil && err != redis.Nil {
		panic(err)
	}

	if version == lastVersion.Version {
		zap.L().Debug("No new published version, will not refetch.")

		if err := c.store.Version.Set(ctx, data.OaklandsVersion{
			Version:    lastVersion.Version,
			LastUpdate: lastVersion.LastUpdate,
			LastCheck:  now,
			NextCheck:  now.Truncate(time.Minute).Add(time.Minute),
		}); err != nil {
			panic(err)
		}

		return
	}

	content, err := oaklands.GetContentSync(ctx, c.opencloud, version)
	if err != nil {
		if errors.Is(err, scripts.ErrModuleErrored) || errors.Is(err, oaklands.ErrNoSections) {
			zap.L().Debug("The most recently fetched version is dead.",
				zap.String("version", version),
			)

			_ = c.store.DeadVersions.Set(ctx, fmt.Sprintf("%s:%s", oaklands.LuauExecutionPlaceID, version), true)

			return
		}

		panic(err)
	}

	for section, reason := range content.Skipped {
		zap.L().Warn("Section was skipped, its stored data will not be updated.",
			zap.String("version", version),
			zap.String("section", section),
			zap.String("reason", reason),
		)
	}

	place, _, err := c.opencloud.Places.GetPlace(ctx, oaklands.UniverseID, oaklands.LuauExecutionPlaceID)
	if err != nil {
		panic(err)
	}

	updateTime, err := time.Parse(time.RFC3339, place.UpdateTime)
	if err != nil {
		panic(err)
	}

	translations := make(map[string]map[string]string, len(content.Translations))
	for locale, values := range content.Translations {
		translations[strings.ToLower(locale)] = values
	}
	if err := c.store.Translations.SetMany(ctx, translations); err != nil {
		panic(err)
	}

	items := map[string]data.OaklandsItem{}
	itemUnlockTimes := map[string]time.Time{}
	for id, item := range content.ItemDetails {
		forms := []data.OaklandsItemForm{}

		for _, form := range item.Forms {
			forms = append(forms, data.OaklandsItemForm{
				FormType:    form.FormType,
				ConvertType: form.ConvertType,
				Data:        form.Data,
			})

			// Sets times for any ConvertObject items so it can be
			// used to decide if the item is viewable yet.
			info, ok := form.Data.(oaklands.ItemFormGiftData)
			if ok && info.ConvertID != nil && *info.ConvertID != "" {
				targetID := *info.ConvertID
				unlockAt := time.Unix(info.UnboxTime, 0)

				current, exists := itemUnlockTimes[targetID]
				if !exists || unlockAt.Before(current) {
					itemUnlockTimes[targetID] = unlockAt
				}
			}
		}

		items[id] = data.OaklandsItem{
			Name:        item.Name,
			DisplayName: item.DisplayName,
			Description: item.Description,
			Category:    item.Category,
			ToolIcon:    item.ToolIcon,
			Forms:       forms,
		}
	}
	if err := c.store.ItemUnlockTimes.SetMany(ctx, itemUnlockTimes); err != nil {
		panic(err)
	}
	if err := c.store.Items.SetMany(ctx, items); err != nil {
		panic(err)
	}

	if err := c.store.StoreStock.SetMany(ctx, content.StoreItems); err != nil {
		panic(err)
	}

	changelogs := map[string]data.OaklandsChangelog{}
	for version, changelog := range content.Changelogs {
		date, err := time.Parse(time.RFC3339, changelog.DateToISO8601())
		if err != nil {
			zap.L().Error(err.Error())
			continue
		}

		changelogs[version] = data.OaklandsChangelog{
			ID:      changelog.ID,
			Version: changelog.Version,
			Date:    date,
			Changed: changelog.Changed,
			Added:   changelog.Added,
			Fixed:   changelog.Fixed,
		}
	}
	if err := c.store.Changelog.SetMany(ctx, changelogs); err != nil {
		panic(err)
	}

	newsletters := map[string]data.OaklandsNewsletter{}
	for id, newsletter := range content.Newsletters.Pages {
		date, err := time.Parse(time.RFC3339, newsletter.DateToISO8601())
		if err != nil {
			panic(err)
		}

		sections := make([]data.OaklandsNewsletterSection, len(newsletter.Sections))
		for i, section := range newsletter.Sections {
			sections[i] = data.OaklandsNewsletterSection{
				Header:  section.Header,
				Content: section.Content,
			}
		}

		newsletters[id] = data.OaklandsNewsletter{
			Date:          date,
			Header:        newsletter.Header,
			Subheader:     newsletter.Subheader,
			BannerImageId: newsletter.BannerImageId,
			Section:       sections,
		}
	}
	if err := c.store.Newsletter.SetMany(ctx, newsletters); err != nil {
		panic(err)
	}
	if content.Newsletters.Latest != "" {
		if err := c.store.NewsletterLatest.Set(ctx, content.Newsletters.Latest); err != nil {
			panic(err)
		}
	}

	buffs := make(map[string][]data.OaklandsDailyMaterialBuffs, len(content.DailyMaterialBuffs))
	for materialType, materials := range content.DailyMaterialBuffs {
		buffs[materialType] = make([]data.OaklandsDailyMaterialBuffs, len(materials))

		for i, material := range materials {
			values := make([]data.OaklandsDailyMaterialBuffValue, len(material.Values))

			for i, value := range material.Values {
				values[i] = data.OaklandsDailyMaterialBuffValue{
					Type:        value.Type,
					BaseValue:   value.BaseValue,
					BuffedValue: value.BuffedValue,
				}
			}

			buffs[materialType][i] = data.OaklandsDailyMaterialBuffs{
				Name:         material.Name,
				DisplayName:  material.DisplayName,
				CurrencyType: material.CurrencyType,
				Multiplier:   material.Multiplier,
				Material:     material.Material,
				Category:     material.Category,
				Values:       values,
			}
		}
	}
	if err := c.store.DailyMaterialBuffs.SetMany(ctx, buffs); err != nil {
		panic(err)
	}

	minimap := []data.OaklandsMinimap{}
	for _, layer := range content.Minimap {
		locations := make([]data.OaklandsMinimapLocation, len(layer.Locations))
		for i, location := range layer.Locations {
			locations[i] = data.OaklandsMinimapLocation{
				Name: location.Name,
				Position: data.OaklandsMinimapLocationPosition{
					X: location.Position.X,
					Y: location.Position.Y,
					Z: location.Position.Z,
				},
				MarkerImageID: location.MarkerImageID,
				Color:         location.Color,
				PropertyID:    location.PropertyID,
				Conditional:   location.Conditional,
			}
		}

		minimap = append(minimap, data.OaklandsMinimap{
			LayerID: layer.LayerID,
			X: data.OaklandsMinimapPosition{
				Min: layer.X.Min,
				Max: layer.X.Max,
			},
			Z: data.OaklandsMinimapPosition{
				Min: layer.Z.Min,
				Max: layer.Z.Max,
			},
			Images:    layer.ImageIDs,
			Locations: locations,
		})
	}
	// The minimap is replaced as a whole, so it can only be set when the section was returned.
	if _, skipped := content.Skipped["Minimap"]; !skipped {
		c.store.Minimap.Set(ctx, minimap)
	}

	index := map[string]data.OaklandsIndexEntry{}
	for category, entries := range content.Index {
		category = strings.ToLower(category)

		for name, entry := range entries {
			sections := make([]data.OaklandsIndexSection, len(entry.Sections))
			for i, section := range entry.Sections {
				sections[i] = data.OaklandsIndexSection{
					ID:          section.ID,
					DisplayName: section.DisplayName,
				}
			}

			variants := make(map[string]data.OaklandsIndexVariant, len(entry.Variants))
			for variantType, variant := range entry.Variants {
				variants[variantType] = data.OaklandsIndexVariant{
					DisplayName: variant.DisplayName,
					Value:       variant.Value,
				}
			}

			drops := make([]data.OaklandsIndexDrop, len(entry.Drops))
			for i, drop := range entry.Drops {
				drops[i] = data.OaklandsIndexDrop{
					Name:        drop.Name,
					DisplayName: drop.DisplayName,
					Chance:      drop.Chance,
				}
			}

			index[category+":"+name] = data.OaklandsIndexEntry{
				Name:        entry.Name,
				Category:    category,
				DisplayName: entry.DisplayName,
				Description: entry.Description,
				Image:       entry.Image,
				Sections:    sections,
				Enemy:       entry.Enemy,
				Tier:        entry.Tier,
				Stats:       entry.Stats,
				Variants:    variants,
				Drops:       drops,
			}
		}
	}
	if err := c.store.Index.SetMany(ctx, index); err != nil {
		panic(err)
	}

	regions := make(map[string]data.OaklandsRegion, len(content.Regions))
	for id, region := range content.Regions {
		var island *data.OaklandsRegionIsland
		if region.Island != nil {
			island = &data.OaklandsRegionIsland{
				ID:          region.Island.ID,
				DisplayName: region.Island.DisplayName,
				Tier:        region.Island.Tier,
			}
		}

		bounds := make([]data.OaklandsRegionBound, len(region.Bounds))
		for i, bound := range region.Bounds {
			bounds[i] = data.OaklandsRegionBound{
				Position: data.OaklandsRegionVector{X: bound.Position.X, Y: bound.Position.Y, Z: bound.Position.Z},
				Size:     data.OaklandsRegionVector{X: bound.Size.X, Y: bound.Size.Y, Z: bound.Size.Z},
				Rotation: data.OaklandsRegionVector{X: bound.Rotation.X, Y: bound.Rotation.Y, Z: bound.Rotation.Z},
			}
		}

		// Categories are lowercased to match how index entries are stored.
		resources := make([]data.OaklandsRegionResource, len(region.Resources))
		for i, resource := range region.Resources {
			ores := make([]data.OaklandsRegionOre, len(resource.Ores))
			for j, ore := range resource.Ores {
				ores[j] = data.OaklandsRegionOre{
					ID:     ore.ID,
					Chance: ore.Chance,
				}
			}

			resources[i] = data.OaklandsRegionResource{
				Category:    strings.ToLower(resource.Category),
				ID:          resource.ID,
				SpawnChance: resource.SpawnChance,
				Ores:        ores,
			}
		}

		regions[id] = data.OaklandsRegion{
			ID:              region.ID,
			DisplayName:     region.DisplayName,
			Description:     region.Description,
			Island:          island,
			Tier:            region.Tier,
			Layer:           region.Layer,
			DiscoveryReward: region.DiscoveryReward,
			Bounds:          bounds,
			Resources:       resources,
		}
	}
	if err := c.store.Regions.SetMany(ctx, regions); err != nil {
		panic(err)
	}

	// Event quests are removed from the game over time, so these are replaced as a whole instead of only
	// being added to. That can only be done when the section was returned.
	if _, skipped := content.Skipped["Quests"]; !skipped {
		if err := c.store.Quests.ReplaceAll(ctx, formatQuests(content.Quests)); err != nil {
			panic(err)
		}
	}
	if _, skipped := content.Skipped["TimedQuests"]; !skipped {
		if err := c.store.TimedQuests.ReplaceAll(ctx, formatTimedQuests(content.TimedQuests)); err != nil {
			panic(err)
		}
	}

	if err := c.store.Version.Set(ctx, data.OaklandsVersion{
		Version:    version,
		LastUpdate: updateTime,
		LastCheck:  now,
		NextCheck:  now.Truncate(time.Minute).Add(time.Minute),
	}); err != nil {
		panic(err)
	}
}

// RefreshClassicShop will fetch and update the classic shop.
// This happens every 12 hours.
func (c *OaklandsCronJobs) RefreshClassicShop(ctx context.Context) {
	// Fetch from the version that the rest of the stored data was synced from.
	synced, err := c.store.Version.Get(ctx)
	if err != nil && err != redis.Nil {
		panic(err)
	}
	if synced.Version == "" {
		return
	}

	items, err := oaklands.GetClassicShop(context.Background(), c.opencloud, synced.Version)
	if err != nil {
		panic(err)
	}

	if err := c.store.StoreStock.Set(ctx, "ClassicStore", items); err != nil {
		panic(err)
	}
}

func (c OaklandsCronJobs) RefreshDailyMaterialBuffs(ctx context.Context) {
	// Fetch from the version that the rest of the stored data was synced from.
	synced, err := c.store.Version.Get(ctx)
	if err != nil && err != redis.Nil {
		panic(err)
	}
	if synced.Version == "" {
		return
	}

	materialBuffs, err := oaklands.GetDailyMaterialBuffs(context.Background(), c.opencloud, synced.Version)
	if err != nil {
		panic(err)
	}
	if materialBuffs == nil {
		return
	}

	buffs := make(map[string][]data.OaklandsDailyMaterialBuffs, len(*materialBuffs))
	for materialType, materials := range *materialBuffs {
		buffs[materialType] = make([]data.OaklandsDailyMaterialBuffs, len(materials))

		for i, material := range materials {
			values := make([]data.OaklandsDailyMaterialBuffValue, len(material.Values))

			for i, value := range material.Values {
				values[i] = data.OaklandsDailyMaterialBuffValue{
					Type:        value.Type,
					BaseValue:   value.BaseValue,
					BuffedValue: value.BuffedValue,
				}
			}

			buffs[materialType][i] = data.OaklandsDailyMaterialBuffs{
				Name:         material.Name,
				DisplayName:  material.DisplayName,
				CurrencyType: material.CurrencyType,
				Multiplier:   material.Multiplier,
				Material:     material.Material,
				Category:     material.Category,
				Values:       values,
			}
		}
	}

	if err := c.store.DailyMaterialBuffs.SetMany(ctx, buffs); err != nil {
		panic(err)
	}
}
