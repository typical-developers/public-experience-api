package oaklands_v1

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi"
	"github.com/go-chi/render"
	"github.com/typical-developers/public-experience-api/cmd/public/rest"
	"github.com/typical-developers/public-experience-api/internal/data"
)

// indexItemImageForms are the item forms whose hosted image is used for an index entry without its own image,
// in order of preference.
var indexItemImageForms = []string{"item", "box", "store"}

// indexMedia returns the media for an index entry. Entries without an index image (like fish) fall back to the
// hosted image of the item with the same ID, since a lot of index entries are also items in-game.
// Items that aren't unlocked yet are skipped, so their images aren't shown early.
func (o *OaklandsV1Routes) indexMedia(entry data.OaklandsIndexEntry, unlockTimes map[string]time.Time) *Media {
	if media := o.newMedia(entry.Image, nil); media != nil {
		return media
	}

	if unlockTime, ok := unlockTimes[entry.Name]; ok && time.Now().Before(unlockTime) {
		return nil
	}

	for _, form := range indexItemImageForms {
		if image := o.assets.URL(entry.Name, form); image != nil {
			return o.newMedia("", image)
		}
	}

	return nil
}

//	@Router			/oaklands/v1/index [GET]
//	@Description	List the material index categories.
//
//	@Tags			Oaklands
//
//	@Param			If-None-Match	header		string	false	"ETag to validate cached response."
//
//	@Success		200				{object}	object{data=[]string}
//	@Failure		500				{object}	rest.ErrorResponse
//	@Failure		503				{object}	rest.ErrorResponse
//
// swagger:ignore
func (o *OaklandsV1Routes) ListIndexCategories(w http.ResponseWriter, r *http.Request) {
	keys, err := o.store.Index.Keys(r.Context())
	if err != nil {
		rest.WriteRESTError(w, r, err)
		return
	}

	// Entries are keyed by `<category>:<id>`.
	categories := map[string]struct{}{}
	for _, key := range keys {
		category, _, _ := strings.Cut(key, ":")
		categories[category] = struct{}{}
	}

	response := rest.Response[[]string]{
		Data: slices.AppendSeq(make([]string, 0, len(categories)), maps.Keys(categories)),
	}
	slices.Sort(response.Data)

	w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=300, stale-while-revalidate=300")
	render.JSON(w, r, response)
}

//	@Router			/oaklands/v1/index/{category} [GET]
//	@Description	List the material index entries in a category, without the entry details.
//
//	@Tags			Oaklands
//
//	@Param			If-None-Match	header		string	false	"ETag to validate cached response."
//	@Param			category		path		string	true	"The category of the entries (trees, rocks, ores, fishing, creatures or forageables)."
//
//	@Success		200				{object}	object{data=[]typicalapi.OaklandsIndexEntryInfo}
//	@Failure		500				{object}	rest.ErrorResponse
//	@Failure		503				{object}	rest.ErrorResponse
//
// swagger:ignore
func (o *OaklandsV1Routes) ListIndex(w http.ResponseWriter, r *http.Request) {
	category := strings.ToLower(chi.URLParam(r, "category"))

	entries, err := o.store.Index.SortedValues(r.Context(), func(a, b data.OaklandsIndexEntry) int {
		return strings.Compare(a.Name, b.Name)
	})
	if err != nil {
		rest.WriteRESTError(w, r, err)
		return
	}

	// Entries without an index image may use their item's image, which needs the item's unlock time.
	withoutImage := []string{}
	for _, entry := range entries {
		if entry.Category == category && o.newMedia(entry.Image, nil) == nil {
			withoutImage = append(withoutImage, entry.Name)
		}
	}
	unlockTimes, err := o.store.ItemUnlockTimes.GetMany(r.Context(), withoutImage...)
	if err != nil {
		rest.WriteRESTError(w, r, err)
		return
	}

	response := rest.Response[[]IndexEntryInfo]{
		Data: []IndexEntryInfo{},
	}
	for _, entry := range entries {
		if entry.Category != category {
			continue
		}

		response.Data = append(response.Data, IndexEntryInfo{
			Category:    entry.Category,
			ID:          entry.Name,
			DisplayName: entry.DisplayName,
			Media:       o.indexMedia(entry, unlockTimes),
		})
	}

	w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=300, stale-while-revalidate=300")
	render.JSON(w, r, response)
}

//	@Router			/oaklands/v1/index/{category}/{id} [GET]
//	@Description	Get a material index entry.
//
//	@Tags			Oaklands
//
//	@Param			If-None-Match	header		string	false	"ETag to validate cached response."
//	@Param			category		path		string	true	"The category of the entry (trees, rocks, ores, fishing, creatures or forageables)."
//	@Param			id				path		string	true	"The ID of the entry (e.g. `BirchTree` or `Rose Gold`)."
//
//	@Success		200				{object}	object{data=typicalapi.OaklandsIndexEntry}
//	@Failure		404				{object}	rest.ErrorResponse
//	@Failure		500				{object}	rest.ErrorResponse
//	@Failure		503				{object}	rest.ErrorResponse
//
// swagger:ignore
func (o *OaklandsV1Routes) GetIndexEntry(w http.ResponseWriter, r *http.Request) {
	category := strings.ToLower(chi.URLParam(r, "category"))
	id := chi.URLParam(r, "id")

	entry, err := o.store.Index.Get(r.Context(), category+":"+id)
	if err != nil {
		rest.WriteLookupError(w, r, err)
		return
	}

	// Same as the item endpoint, an item without an unlock time is treated as unlocked.
	unlockTimes := map[string]time.Time{}
	if unlockTime, err := o.store.ItemUnlockTimes.Get(r.Context(), entry.Name); err == nil {
		unlockTimes[entry.Name] = unlockTime
	}

	response := rest.Response[IndexEntry]{Data: IndexEntry{
		OaklandsIndexEntryInfo: IndexEntryInfo{
			Category:    entry.Category,
			ID:          entry.Name,
			DisplayName: entry.DisplayName,
			Media:       o.indexMedia(entry, unlockTimes),
		},
		Description: entry.Description,
		Regions:     make([]IndexRegion, len(entry.Sections)),
		Enemy:       entry.Enemy,
		Tier:        entry.Tier,
		Stats:       entry.Stats,
		Variants:    make(map[string]IndexVariant, len(entry.Variants)),
		Drops:       make([]IndexDrop, len(entry.Drops)),
	}}

	for i, section := range entry.Sections {
		response.Data.Regions[i] = IndexRegion{
			ID:          section.ID,
			DisplayName: section.DisplayName,
		}
	}

	for variantType, variant := range entry.Variants {
		response.Data.Variants[variantType] = IndexVariant{
			DisplayName: variant.DisplayName,
			Value:       variant.Value,
		}
	}

	for i, drop := range entry.Drops {
		response.Data.Drops[i] = IndexDrop{
			ID:          drop.Name,
			DisplayName: drop.DisplayName,
			Chance:      drop.Chance,
		}
	}

	w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=300, stale-while-revalidate=300")
	render.JSON(w, r, response)
}
