package data

import (
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/typical-developers/public-experience-api/internal/oaklands"
)

type OaklandsConfig struct {
	NewsletterOverride string
	HiddenNewsletters  []string
	Flags              map[string]bool // Every config entry that is either on or off, keyed by name.
}

// IsEnabled returns whether a flag is currently on. The live config is used when it has the flag,
// otherwise it falls back to the game's default. Anything without a flag is always on.
func (c *OaklandsConfig) IsEnabled(flag *OaklandsFlag) bool {
	if flag == nil {
		return true
	}

	if enabled, ok := c.Flags[flag.Name]; ok {
		return enabled
	}

	return flag.Default
}

type OaklandsVersion struct {
	Version    string
	LastUpdate time.Time
	LastCheck  time.Time
	NextCheck  time.Time
}

type OaklandsItemFormStore struct {
	Currency string
	Price    float64
}

type OaklandsItemFormItem struct {
	Stats map[string]any
}

type OaklandsItemFormUnboxType struct {
	FormType    string
	ConvertType *string
}

type OaklandsItemFormGift struct {
	UnboxTime  int64
	UnboxTypes []OaklandsItemFormUnboxType
	ConvertID  *string
}

func (f *OaklandsItemFormGift) IsOpened() bool {
	if time.Now().After(time.Unix(f.UnboxTime, 0)) {
		return true
	}

	return false
}

type OaklandsItemForm struct {
	FormType    string
	ConvertType *string
	Data        any
}

func (f *OaklandsItemForm) UnmarshalJSON(raw []byte) error {
	var form struct {
		FormType    string
		ConvertType *string
		Data        json.RawMessage
	}

	if err := json.Unmarshal(raw, &form); err != nil {
		return err
	}

	var decoded any

	switch form.FormType {
	case "store":
		var store OaklandsItemFormStore
		if err := json.Unmarshal(form.Data, &store); err != nil {
			return err
		}
		decoded = store
	case "gift":
		var gift OaklandsItemFormGift
		if err := json.Unmarshal(form.Data, &gift); err != nil {
			return err
		}
		decoded = gift
	case "item":
		var item OaklandsItemFormItem
		if err := json.Unmarshal(form.Data, &item); err != nil {
			return err
		}
		decoded = item
	default:
		if len(form.Data) > 0 {
			if err := json.Unmarshal(form.Data, &decoded); err != nil {
				return err
			}
		}
	}

	*f = OaklandsItemForm{
		FormType:    form.FormType,
		ConvertType: form.ConvertType,
		Data:        decoded,
	}

	return nil
}

type OaklandsItem struct {
	Name        string
	DisplayName string
	Description string
	// The name of the category the item is defined under in game (e.g. Christmas2023).
	Category string
	// The Roblox image of the item's tool icon. Nil when the item doesn't have one.
	ToolIcon *string
	Forms    []OaklandsItemForm
}

type OaklandsChangelog struct {
	ID      int32
	Version string
	Date    time.Time
	Changed []string
	Added   []string
	Fixed   []string
}

type OaklandsNewsletterSection struct {
	Header  string
	Content []any
}

func (s *OaklandsNewsletterSection) UnmarshalJSON(raw []byte) error {
	var section oaklands.NewsletterSection
	if err := json.Unmarshal(raw, &section); err != nil {
		return err
	}

	s.Header = section.Header
	s.Content = section.Content

	return nil
}

type OaklandsNewsletter struct {
	Date          time.Time
	Header        string
	Subheader     string
	BannerImageId string
	Section       []OaklandsNewsletterSection
}

type OaklandsDailyMaterialBuffValue struct {
	Type        string
	BaseValue   float32
	BuffedValue float32
}

type OaklandsDailyMaterialBuffs struct {
	Name         string
	DisplayName  string
	CurrencyType string
	Multiplier   float32
	Material     string // The material's internal name, which is its ID in the material index.
	Category     string // The material index category that holds the material, empty if it is not in the index.
	Values       []OaklandsDailyMaterialBuffValue
}

type OaklandsMinimapPosition struct {
	Min int64
	Max int64
}

type OaklandsMinimapLocationPosition struct {
	X float64
	Y float64
	Z float64
}

type OaklandsMinimapLocation struct {
	Name          string
	Position      OaklandsMinimapLocationPosition
	MarkerImageID *string
	Color         string
	PropertyID    *int64
	Conditional   bool
}

type OaklandsMinimap struct {
	LayerID   string
	X         OaklandsMinimapPosition
	Z         OaklandsMinimapPosition
	Images    []string
	Locations []OaklandsMinimapLocation
}

type OaklandsIndexSection struct {
	ID          string
	DisplayName string
}

type OaklandsIndexVariant struct {
	DisplayName string
	Value       *float64
}

type OaklandsIndexDrop struct {
	Name        string
	DisplayName string
	Chance      float64
}

type OaklandsIndexEntry struct {
	Name        string
	Category    string
	DisplayName string
	Description string
	Image       string
	Sections    []OaklandsIndexSection
	Enemy       bool
	Tier        *int64
	Stats       map[string]any
	Variants    map[string]OaklandsIndexVariant
	Drops       []OaklandsIndexDrop
}

type OaklandsRegionVector struct {
	X float64
	Y float64
	Z float64
}

type OaklandsRegionBound struct {
	Position OaklandsRegionVector
	Size     OaklandsRegionVector
	Rotation OaklandsRegionVector
}

type OaklandsRegionIsland struct {
	ID          string
	DisplayName string
	Tier        int64
}

type OaklandsRegionOre struct {
	ID     string
	Chance float64
}

type OaklandsRegionResource struct {
	Category    string
	ID          string
	SpawnChance *float64
	Ores        []OaklandsRegionOre
}

type OaklandsRegion struct {
	ID              string
	DisplayName     string
	Description     string
	Island          *OaklandsRegionIsland
	Tier            int64
	Layer           int64
	DiscoveryReward int64
	Bounds          []OaklandsRegionBound
	Resources       []OaklandsRegionResource
}

type OaklandsFlag struct {
	Name    string
	Default bool // The value used when the live config doesn't set it.
}

// OaklandsRange is an inclusive range. Min and Max are the same when the value is fixed.
type OaklandsRange struct {
	Min int64
	Max int64
}

type OaklandsQuestIndexEntry struct {
	Category string // Lowercased to match how index entries are stored.
	ID       string
}

type OaklandsQuestTask struct {
	ID           string
	Text         string
	Goal         int64
	Kind         *string                   // What the goal counts (e.g. Cash, Item, Index). Nil when it isn't known.
	Items        []string                  // Getting any one of these items completes the task.
	IndexEntries []OaklandsQuestIndexEntry // The index entries that count towards the goal.
}

type OaklandsQuestReward struct {
	Type        string  // currency, item or other.
	ID          *string // The currency or item ID. Nil when the type is other.
	DisplayName string
	Quantity    OaklandsRange
	Image       *string
}

type OaklandsQuestRequirements struct {
	TutorialCompleted bool
	Quest             *string // The quest that has to be completed first.
	ToolTier          *int64  // The axe or pickaxe tier that has to be owned.
}

type OaklandsQuestCost struct {
	Currency string
	Amount   int64
}

type OaklandsQuest struct {
	ID                  string
	Quest               string // The name of the quest in game, which is shared by all of its variants.
	Variant             *string
	DisplayName         string
	Description         string
	Category            string
	LayoutOrder         int64
	Repeatable          bool
	StartsAutomatically bool          // False when something in the world starts the quest (e.g. talking to an NPC).
	Flag                *OaklandsFlag // Nil when the quest is always available. See OaklandsConfig.IsEnabled.
	Requirements        OaklandsQuestRequirements
	Cost                *OaklandsQuestCost
	Tasks               []OaklandsQuestTask
	Rewards             []OaklandsQuestReward
}

type OaklandsTimedQuestOption struct {
	DisplayName string
	Description string
	TaskText    string // Has {goal} in place of the goal, since it is rolled.
	Image       *string
	Tier        *int64
	Category    *string // Lowercased to match how index entries are stored. Nil when it isn't for a specific material.
	Material    *string
	Goal        OaklandsRange
	Reward      OaklandsRange
}

type OaklandsTimedQuestType struct {
	ID               string
	Weight           float64 // Split evenly between the options of the type that a player can be offered.
	Rarity           string
	OneOptionPerTier bool // Whether a player is offered one random option per tool tier they have unlocked.
	Options          []OaklandsTimedQuestOption
}

type OaklandsTimedQuestPeriod struct {
	ID              string
	Category        string
	LayoutOrder     int64
	Flag            *OaklandsFlag // Nil when the period is always available. See OaklandsConfig.IsEnabled.
	Reset           string        // daily (midnight Eastern) or weekly (midnight Eastern going into Monday).
	Rounds          int64
	CardsPerRound   int64
	BonusChance     float64
	BonusMultiplier float64
	RewardCurrency  string
	Types           []OaklandsTimedQuestType
}

type OaklandsStore struct {
	Config       *RedisValue[OaklandsConfig]
	Version      *RedisValue[OaklandsVersion]
	DeadVersions *RedisHash[bool]

	StoreStock      *RedisHash[[]string]
	Items           *RedisHash[OaklandsItem]
	ItemUnlockTimes *RedisHash[time.Time]

	DailyMaterialBuffs *RedisHash[[]OaklandsDailyMaterialBuffs]

	Changelog        *RedisHash[OaklandsChangelog]
	Newsletter       *RedisHash[OaklandsNewsletter]
	NewsletterLatest *RedisValue[string]
	Translations     *RedisHash[map[string]string]

	Minimap *RedisValue[[]OaklandsMinimap]

	// Index entries are keyed by `<category>:<name>`, with the category lowercased.
	Index *RedisHash[OaklandsIndexEntry]

	Regions *RedisHash[OaklandsRegion]

	// Quests are keyed by ID, and timed quests are keyed by period (e.g. Daily).
	Quests      *RedisHash[OaklandsQuest]
	TimedQuests *RedisHash[OaklandsTimedQuestPeriod]
}

func NewOaklandsStore(c redis.UniversalClient) *OaklandsStore {
	return &OaklandsStore{
		Config:       NewRedisValue[OaklandsConfig](c, "oaklands:config"),
		Version:      NewRedisValue[OaklandsVersion](c, "oaklands:version"),
		DeadVersions: NewRedisHash[bool](c, "oaklands:dead_versions"),

		StoreStock:      NewRedisHash[[]string](c, "oaklands:store_stock"),
		Items:           NewRedisHash[OaklandsItem](c, "oaklands:items"),
		ItemUnlockTimes: NewRedisHash[time.Time](c, "oaklands:items_unlock_times"),

		DailyMaterialBuffs: NewRedisHash[[]OaklandsDailyMaterialBuffs](c, "oaklands:daily_material_buffs"),

		Changelog:        NewRedisHash[OaklandsChangelog](c, "oaklands:changelog"),
		Newsletter:       NewRedisHash[OaklandsNewsletter](c, "oaklands:newsletter"),
		NewsletterLatest: NewRedisValue[string](c, "oaklands:newsletter_latest"),
		Translations:     NewRedisHash[map[string]string](c, "oaklands:translations"),

		Minimap: NewRedisValue[[]OaklandsMinimap](c, "oaklands:minimap"),

		Index: NewRedisHash[OaklandsIndexEntry](c, "oaklands:index"),

		Regions: NewRedisHash[OaklandsRegion](c, "oaklands:regions"),

		Quests:      NewRedisHash[OaklandsQuest](c, "oaklands:quests"),
		TimedQuests: NewRedisHash[OaklandsTimedQuestPeriod](c, "oaklands:timed_quests"),
	}
}
