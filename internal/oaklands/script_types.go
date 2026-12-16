package oaklands

import (
	"encoding/json"
	"strings"
	"time"
)

type Translations map[string]map[string]string

// DateToISO8601 will convert the date (i.e. January 1st, 2026 to an ISO8601 formatted date in UTC)
func dateToISO8601(dateStr string) string {
	// Remove ordinal suffixes to match the "January 2, 2006" layout
	replacer := strings.NewReplacer("st,", ",", "nd,", ",", "rd,", ",", "th,", ",")
	dateStr = replacer.Replace(dateStr)

	t, err := time.Parse("January 2, 2006", dateStr)
	if err != nil {
		return dateStr
	}

	return t.UTC().Format(time.RFC3339)
}

type NewsletterContentType string

var (
	NewsletterContentTypeParagraph     NewsletterContentType = "Paragraph"
	NewsletterContentTypeImage         NewsletterContentType = "Image"
	NewsletterContentTypeImageCarousel NewsletterContentType = "ImageCarousel"
	NewsletterContentTypeVideo         NewsletterContentType = "Video"
)

type NewsletterBaseContent struct {
	Type NewsletterContentType `json:"Type"`
}

type NewsletterParagraph struct {
	NewsletterBaseContent
	Text string `json:"Text"`
}

type NewsletterImage struct {
	NewsletterBaseContent
	ImageId string `json:"ImageId"`
}

type NewsletterImageCarousel struct {
	NewsletterBaseContent
	ImageIds []string `json:"ImageIds"`
}

type NewsletterVideo struct {
	NewsletterBaseContent
	VideoId string `json:"VideoId"`
}

type NewsletterSection struct {
	Header  string `json:"Header"`
	Content []any  `json:"Content"`
}

type Newsletter struct {
	Date          string              `json:"Date"`
	Header        string              `json:"Header"`
	Subheader     string              `json:"Subheader"`
	BannerImageId string              `json:"BannerImageId"`
	Sections      []NewsletterSection `json:"Sections"`
}

func (n *Newsletter) DateToISO8601() string {
	return dateToISO8601(n.Date)
}

func (n *NewsletterSection) UnmarshalJSON(data []byte) error {
	var raw struct {
		Header  string            `json:"Header"`
		Content []json.RawMessage `json:"Content"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	n.Header = raw.Header
	n.Content = make([]any, 0, len(raw.Content))

	for _, item := range raw.Content {
		var base NewsletterBaseContent
		if err := json.Unmarshal(item, &base); err != nil {
			return err
		}

		switch base.Type {
		case NewsletterContentTypeParagraph:
			var paragraph NewsletterParagraph
			if err := json.Unmarshal(item, &paragraph); err != nil {
				return err
			}
			n.Content = append(n.Content, paragraph)
		case NewsletterContentTypeImage:
			var image NewsletterImage
			if err := json.Unmarshal(item, &image); err != nil {
				return err
			}
			n.Content = append(n.Content, image)
		case NewsletterContentTypeImageCarousel:
			var carousel NewsletterImageCarousel
			if err := json.Unmarshal(item, &carousel); err != nil {
				return err
			}
			n.Content = append(n.Content, carousel)
		case NewsletterContentTypeVideo:
			var video NewsletterVideo
			if err := json.Unmarshal(item, &video); err != nil {
				return err
			}
			n.Content = append(n.Content, video)
		default:
			n.Content = append(n.Content, base)
		}
	}

	return nil
}

type ChangelogVersion struct {
	ID      int32    `json:"_Id"`
	Version string   `json:"Version"`
	Date    string   `json:"Date"`
	Changed []string `json:"Changed"`
	Added   []string `json:"Added"`
	Fixed   []string `json:"Fixed"`
}

func (c *ChangelogVersion) DateToISO8601() string {
	return dateToISO8601(c.Date)
}

type StockMarketValue struct {
	Type         string  `json:"Type"`
	BaseValue    float32 `json:"BaseValue"`
	CurrentValue float32 `json:"CurrentValue"`
}

type StockMarketMaterial struct {
	Name              string             `json:"Name"`
	DisplayName       string             `json:"DisplayName"`
	CurrencyType      string             `json:"CurrencyType"`
	CurrentMultiplier float32            `json:"CurrentMultiplier"`
	LastMultiplier    float32            `json:"LastMultiplier"`
	Values            []StockMarketValue `json:"Values"`
}

type DailyMateriaBuffValue struct {
	Type        string  `json:"Type"`
	BaseValue   float32 `json:"BaseValue"`
	BuffedValue float32 `json:"BuffedValue"`
}

type DailyMaterialBuff struct {
	Name         string                  `json:"Name"`
	DisplayName  string                  `json:"DisplayName"`
	CurrencyType string                  `json:"CurrencyType"`
	Multiplier   float32                 `json:"Multiplier"`
	Material     string                  `json:"Material"`
	Category     string                  `json:"Category"`
	Values       []DailyMateriaBuffValue `json:"Values"`
}

type ItemForm struct {
	FormType    string  `json:"FormType"`
	ConvertType *string `json:"ConvertType,omitempty"`
	Data        any     `json:"Data"`
}

type ItemFormStoreData struct {
	Currency string  `json:"Currency"`
	Price    float64 `json:"Price"`
}

type ItemFormItemData struct {
	Stats map[string]any `json:"Stats"`
}

type ItemFormUnboxType struct {
	FormType    string  `json:"FormType"`
	ConvertType *string `json:"ConvertType,omitempty"`
}

type ItemFormGiftData struct {
	UnboxTime  int64               `json:"UnboxTime"`
	UnboxTypes []ItemFormUnboxType `json:"UnboxTypes"`
	ConvertID  *string             `json:"ConvertID"`
}

func (f *ItemForm) UnmarshalJSON(data []byte) error {
	var raw struct {
		FormType    string          `json:"FormType"`
		ConvertType *string         `json:"ConvertType"`
		Data        json.RawMessage `json:"Data"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	f.FormType = raw.FormType
	f.ConvertType = raw.ConvertType

	// Forms without any data (e.g. structure) omit it.
	if len(raw.Data) == 0 || string(raw.Data) == "null" {
		return nil
	}

	switch raw.FormType {
	case "store":
		var storeData ItemFormStoreData
		if err := json.Unmarshal(raw.Data, &storeData); err != nil {
			return err
		}
		f.Data = storeData
	case "gift":
		var giftData ItemFormGiftData
		if err := json.Unmarshal(raw.Data, &giftData); err != nil {
			return err
		}
		f.Data = giftData
	case "item":
		var itemData ItemFormItemData
		if err := json.Unmarshal(raw.Data, &itemData); err != nil {
			return err
		}
		f.Data = itemData
	default:
		var data map[string]any
		if err := json.Unmarshal(raw.Data, &data); err != nil {
			return err
		}

		f.Data = data
	}

	return nil
}

type ItemDetails struct {
	Name        string `json:"Name"`
	DisplayName string `json:"DisplayName"`
	Description string `json:"Description"`
	// The name of the category the item is defined under in game (e.g. Christmas2023).
	Category string `json:"Category"`
	// The Roblox image of the item's tool icon. Nil when the item doesn't have one.
	ToolIcon *string    `json:"ToolIcon"`
	Forms    []ItemForm `json:"Forms"`
}

type MinimapPosition struct {
	Min int64 `json:"Min"`
	Max int64 `json:"Max"`
}

type MinimapLocationPosition struct {
	X float64 `json:"X"`
	Y float64 `json:"Y"`
	Z float64 `json:"Z"`
}

type MinimapLocation struct {
	Name          string                  `json:"Name"`
	Position      MinimapLocationPosition `json:"Position"`
	MarkerImageID *string                 `json:"MarkerImageID"`
	Color         string                  `json:"Color"`
	PropertyID    *int64                  `json:"PropertyID"`
	Conditional   bool                    `json:"Conditional"`
}

type MinimapLayer struct {
	LayerID   string            `json:"LayerID"`
	X         MinimapPosition   `json:"X"`
	Z         MinimapPosition   `json:"Z"`
	ImageIDs  []string          `json:"ImageIDs"`
	Locations []MinimapLocation `json:"Locations"`
}

type IndexSection struct {
	ID          string `json:"ID"`
	DisplayName string `json:"DisplayName"`
}

type IndexVariant struct {
	DisplayName string   `json:"DisplayName"`
	Value       *float64 `json:"Value"`
}

type IndexDrop struct {
	Name        string  `json:"Name"`
	DisplayName string  `json:"DisplayName"`
	Chance      float64 `json:"Chance"`
}

type IndexEntry struct {
	Name        string                  `json:"Name"`
	Category    string                  `json:"Category"`
	DisplayName string                  `json:"DisplayName"`
	Description string                  `json:"Description"`
	Image       string                  `json:"Image"`
	Sections    []IndexSection          `json:"Sections"`
	Enemy       bool                    `json:"Enemy"`
	Tier        *int64                  `json:"Tier"`
	Stats       map[string]any          `json:"Stats"`
	Variants    map[string]IndexVariant `json:"Variants"`
	Drops       []IndexDrop             `json:"Drops"`
}

type RegionVector struct {
	X float64 `json:"X"`
	Y float64 `json:"Y"`
	Z float64 `json:"Z"`
}

type RegionBound struct {
	Position RegionVector `json:"Position"`
	Size     RegionVector `json:"Size"`
	Rotation RegionVector `json:"Rotation"`
}

type RegionIsland struct {
	ID          string `json:"ID"`
	DisplayName string `json:"DisplayName"`
	Tier        int64  `json:"Tier"`
}

type RegionOre struct {
	ID     string  `json:"ID"`
	Chance float64 `json:"Chance"`
}

type RegionResource struct {
	Category    string      `json:"Category"`
	ID          string      `json:"ID"`
	SpawnChance *float64    `json:"SpawnChance"`
	Ores        []RegionOre `json:"Ores"`
}

type Region struct {
	ID              string           `json:"ID"`
	DisplayName     string           `json:"DisplayName"`
	Description     string           `json:"Description"`
	Island          *RegionIsland    `json:"Island"`
	Tier            int64            `json:"Tier"`
	Layer           int64            `json:"Layer"`
	DiscoveryReward int64            `json:"DiscoveryReward"`
	Bounds          []RegionBound    `json:"Bounds"`
	Resources       []RegionResource `json:"Resources"`
}
