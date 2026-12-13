package oaklands_v1

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/go-chi/chi"
	"github.com/go-chi/render"
	"github.com/typical-developers/public-experience-api/cmd/public/rest"
	"github.com/typical-developers/public-experience-api/internal/data"
	"github.com/typical-developers/public-experience-api/pkg/httpx"
)

func (o *OaklandsV1Routes) storeRestockTime(name string, now time.Time) *time.Time {
	switch name {
	case "ClassicStore":
		now = now.UTC()

		next := time.Date(
			now.Year(), now.Month(), now.Day(),
			4, 0, 0, 0, time.UTC,
		)

		for !next.After(now) {
			next = next.Add(12 * time.Hour)
		}

		return &next
	default:
		return nil
	}
}

// itemStores returns the names of the stores that currently stock the item, sorted by name.
func (o *OaklandsV1Routes) itemStores(ctx context.Context, id string) ([]string, error) {
	names, err := o.store.StoreStock.Keys(ctx)
	if err != nil {
		return nil, err
	}

	stock, err := o.store.StoreStock.GetMany(ctx, names...)
	if err != nil {
		return nil, err
	}

	stores := []string{}
	for name, items := range stock {
		if slices.Contains(items, id) {
			stores = append(stores, name)
		}
	}
	slices.Sort(stores)

	return stores, nil
}

func (o *OaklandsV1Routes) sortStoreItems(items []StoreItem, sortBy, orderBy string) []StoreItem {
	descending := orderBy == "desc"

	sort.SliceStable(items, func(i, j int) bool {
		if sortBy == "name" || items[i].Price == items[j].Price {
			if descending {
				return items[i].ID > items[j].ID
			}
			return items[i].ID < items[j].ID
		}

		if descending {
			return items[i].Price > items[j].Price
		}

		return items[i].Price < items[j].Price
	})

	return items
}

//	@Router			/oaklands/v1/stores/{store_name} [GET]
//	@Description	Fetch the items inside of a specific store.
//
//	@Tags			Oaklands
//
//	@Param			If-None-Match	header		string	false	"ETag to validate cached response."
//	@Param			store_name		path		string	true	"The name of the store that you want to fetch.<br>You can fetch a list of stores by requesting [`/oaklands/v1/stores`](/#tag/oaklands/GET/oaklands/v1/stores)."
//	@Param			sort_by			query		string	false	"The value to sort by."			default(price)	enums(price, name)
//	@Param			order_by		query		string	false	"The direction to order by."	default(desc)	enums(desc, asc)
//
//	@Success		200				{object}	object{restock_at=time.Time,data=[]typicalapi.OaklandsStoreItem}
//	@Failure		404				{object}	rest.ErrorResponse
//	@Failure		500				{object}	rest.ErrorResponse
//	@Failure		503				{object}	rest.ErrorResponse
//
// swagger:ignore
func (o *OaklandsV1Routes) GetStore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	storeName := chi.URLParam(r, "store_name")
	sortBy := httpx.QueryGet(r, "sort_by", "price")
	order := httpx.QueryGet(r, "order_by", "desc")

	stock, err := o.store.StoreStock.Get(ctx, storeName)
	if err != nil {
		rest.WriteLookupError(w, r, err)
		return
	}

	unlockTimes, err := o.store.ItemUnlockTimes.GetMany(ctx, stock...)
	if err != nil {
		rest.WriteRESTError(w, r, err)
		return
	}
	now := time.Now()

	items, err := o.store.Items.GetMany(ctx, stock...)
	if err != nil {
		rest.WriteRESTError(w, r, err)
		return
	}

	response := StoreResponse{
		RestockAt: o.storeRestockTime(storeName, now),
		Response: rest.Response[[]StoreItem]{
			Data: make([]StoreItem, 0, len(items)),
		},
	}

	for _, name := range stock {
		if unlockAt, ok := unlockTimes[name]; ok && now.Before(unlockAt) {
			continue
		}
		item, ok := items[name]
		if !ok {
			continue
		}

		details := StoreItem{
			ID:          item.Name,
			DisplayName: item.DisplayName,
			Description: item.Description,
		}
		for _, form := range item.Forms {
			storeInfo, ok := form.Data.(data.OaklandsItemFormStore)
			if !ok {
				continue
			}

			details.Media = o.newMedia("", o.assets.URL(item.Name, form.FormType))
			details.Currency = storeInfo.Currency
			details.Price = storeInfo.Price
			break
		}
		response.Data = append(response.Data, details)
	}
	response.Data = o.sortStoreItems(response.Data, sortBy, order)

	render.JSON(w, r, response)
}

//	@Router			/oaklands/v1/stores [GET]
//	@Description	List the available stores.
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
func (o *OaklandsV1Routes) ListStores(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	stores, err := o.store.StoreStock.Keys(ctx)
	if err != nil {
		rest.WriteRESTError(w, r, err)
		return
	}

	sort.Strings(stores)
	response := rest.Response[[]string]{Data: stores}
	render.JSON(w, r, response)
}
