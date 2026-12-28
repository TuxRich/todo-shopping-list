package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"todo-app/internal/database"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) handleShoppingLists(w http.ResponseWriter, r *http.Request) {
	lists, err := h.db.GetShoppingLists()
	if dbError(w, err) {
		return
	}
	categories, err := h.db.GetCategories()
	if dbError(w, err) {
		return
	}
	data := map[string]interface{}{
		"ActiveNav":  "shopping",
		"Title":      "Shopping Lists",
		"Lists":      lists,
		"Categories": categories,
	}
	h.render(w, r, "templates/shopping.html", data)
}

func (h *Handler) handleCreateShoppingList(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	name, ok := requiredField(w, r, "name", "Name")
	if !ok {
		return
	}
	list := &database.ShoppingList{Name: name}
	if catID := r.FormValue("category_id"); catID != "" {
		id, _ := strconv.ParseInt(catID, 10, 64)
		if id > 0 {
			list.CategoryID = &id
		}
	}
	if dbError(w, h.db.CreateShoppingList(list)) {
		return
	}
	navigate(w, r, "/shopping/"+strconv.FormatInt(list.ID, 10))
}

func (h *Handler) handleShoppingDetail(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	list, err := h.db.GetShoppingList(id)
	if lookupError(w, err, "List not found") {
		return
	}
	sort := r.URL.Query().Get("sort")
	items, err := h.db.GetShoppingItems(id, sort)
	if dbError(w, err) {
		return
	}
	categories, err := h.db.GetCategories()
	if dbError(w, err) {
		return
	}
	tags, err := h.db.GetTags()
	if dbError(w, err) {
		return
	}
	data := map[string]interface{}{
		"ActiveNav":  "shopping",
		"Title":      list.Name,
		"List":       list,
		"ListID":     id,
		"Items":      items,
		"Categories": categories,
		"Tags":       tags,
		"Sort":       sort,
	}
	h.render(w, r, "templates/shopping_detail.html", data)
}

func (h *Handler) handleUpdateShoppingList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	r.ParseForm()
	name, ok := requiredField(w, r, "name", "Name")
	if !ok {
		return
	}
	list := &database.ShoppingList{ID: id, Name: name}
	if catID := r.FormValue("category_id"); catID != "" {
		cid, _ := strconv.ParseInt(catID, 10, 64)
		if cid > 0 {
			list.CategoryID = &cid
		}
	}
	if dbError(w, h.db.UpdateShoppingList(list)) {
		return
	}
	reload(w, r, "/shopping/"+strconv.FormatInt(id, 10), "sort")
}

func (h *Handler) handleDeleteShoppingList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if dbError(w, h.db.DeleteShoppingList(id)) {
		return
	}
	navigate(w, r, "/shopping")
}

func (h *Handler) handleCreateShoppingItem(w http.ResponseWriter, r *http.Request) {
	listID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if _, err := h.db.GetShoppingList(listID); lookupError(w, err, "List not found") {
		return
	}
	r.ParseForm()
	name, ok := requiredField(w, r, "name", "Name")
	if !ok {
		return
	}
	qty, _ := strconv.Atoi(r.FormValue("quantity"))
	if qty < 1 {
		qty = 1
	}
	unit := strings.TrimSpace(r.FormValue("unit"))

	item := &database.ShoppingItem{
		ListID:   listID,
		Name:     name,
		Quantity: qty,
		Unit:     unit,
	}
	if catID := r.FormValue("category_id"); catID != "" {
		cid, _ := strconv.ParseInt(catID, 10, 64)
		if cid > 0 {
			item.CategoryID = &cid
		}
	}

	existing, err := h.db.FindShoppingItemByName(listID, name)
	if dbError(w, err) {
		return
	}
	if existing != nil {
		if qty == 1 {
			qty = 0 // the form's default, so not something the user asked for
		}
		if dbError(w, h.db.ReactivateShoppingItem(existing.ID, qty, unit, item.CategoryID, formTagIDs(r))) {
			return
		}
		h.renderShoppingItems(w, r, listID)
		return
	}

	if dbError(w, h.db.CreateShoppingItemWithTags(item, formTagIDs(r))) {
		return
	}

	h.renderShoppingItems(w, r, listID)
}

func (h *Handler) handleGetShoppingItemEdit(w http.ResponseWriter, r *http.Request) {
	itemID, _ := strconv.ParseInt(chi.URLParam(r, "itemID"), 10, 64)
	item, err := h.db.GetShoppingItem(itemID)
	if lookupError(w, err, "Item not found") {
		return
	}
	categories, err := h.db.GetCategories()
	if dbError(w, err) {
		return
	}
	tags, err := h.db.GetTags()
	if dbError(w, err) {
		return
	}
	var itemTagIDs []int64
	for _, t := range item.Tags {
		itemTagIDs = append(itemTagIDs, t.ID)
	}
	h.renderPartial(w, "shopping-item-edit-form", map[string]interface{}{
		"Item":       item,
		"Categories": categories,
		"Tags":       tags,
		"ItemTagIDs": itemTagIDs,
	})
}

func (h *Handler) handleUpdateShoppingItem(w http.ResponseWriter, r *http.Request) {
	itemID, _ := strconv.ParseInt(chi.URLParam(r, "itemID"), 10, 64)

	item, err := h.db.GetShoppingItem(itemID)
	if lookupError(w, err, "Item not found") {
		return
	}

	r.ParseForm()
	name, ok := requiredField(w, r, "name", "Name")
	if !ok {
		return
	}
	if name != item.Name {
		existing, err := h.db.FindShoppingItemByName(item.ListID, name)
		if dbError(w, err) {
			return
		}
		if existing != nil && existing.ID != item.ID {
			http.Error(w, "An item with that name is already on the list", http.StatusConflict)
			return
		}
	}
	item.Name = name
	qty, _ := strconv.Atoi(r.FormValue("quantity"))
	if qty < 1 {
		qty = 1
	}
	item.Quantity = qty
	item.Unit = strings.TrimSpace(r.FormValue("unit"))
	if catID := r.FormValue("category_id"); catID != "" {
		cid, _ := strconv.ParseInt(catID, 10, 64)
		if cid > 0 {
			item.CategoryID = &cid
		} else {
			item.CategoryID = nil
		}
	} else {
		item.CategoryID = nil
	}
	if dbError(w, h.db.UpdateShoppingItemWithTags(item, formTagIDs(r))) {
		return
	}

	h.renderShoppingItems(w, r, item.ListID)
}

func (h *Handler) handleDeleteShoppingItem(w http.ResponseWriter, r *http.Request) {
	itemID, _ := strconv.ParseInt(chi.URLParam(r, "itemID"), 10, 64)
	item, err := h.db.GetShoppingItem(itemID)
	if lookupError(w, err, "Item not found") {
		return
	}
	if dbError(w, h.db.DeleteShoppingItem(itemID)) {
		return
	}
	h.renderShoppingItems(w, r, item.ListID)
}

func (h *Handler) handleSetShoppingItemPurchased(w http.ResponseWriter, r *http.Request) {
	itemID, _ := strconv.ParseInt(chi.URLParam(r, "itemID"), 10, 64)
	item, err := h.db.GetShoppingItem(itemID)
	if lookupError(w, err, "Item not found") {
		return
	}
	purchased, err := strconv.ParseBool(r.FormValue("purchased"))
	if err != nil {
		http.Error(w, "Invalid purchased value", http.StatusBadRequest)
		return
	}
	if dbError(w, h.db.SetShoppingItemPurchased(itemID, purchased)) {
		return
	}
	h.renderShoppingItems(w, r, item.ListID)
}

func (h *Handler) handleSetShoppingItemTags(w http.ResponseWriter, r *http.Request) {
	itemID, _ := strconv.ParseInt(chi.URLParam(r, "itemID"), 10, 64)
	item, err := h.db.GetShoppingItem(itemID)
	if lookupError(w, err, "Item not found") {
		return
	}
	r.ParseForm()
	if dbError(w, h.db.SetShoppingItemTags(itemID, formTagIDs(r))) {
		return
	}
	h.renderShoppingItems(w, r, item.ListID)
}

func (h *Handler) handleReorderShoppingItems(w http.ResponseWriter, r *http.Request) {
	listID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var body struct {
		ItemIDs []int64 `json:"item_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if dbError(w, h.db.ReorderShoppingItems(listID, body.ItemIDs)) {
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleSearchShoppingHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("name")
	if q == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	results, err := h.db.SearchShoppingHistory(q)
	if dbError(w, err) {
		return
	}
	h.renderPartial(w, "shopping-history-results", results)
}

func (h *Handler) renderShoppingItems(w http.ResponseWriter, r *http.Request, listID int64) {
	sort := pageParam(r, "sort")
	items, err := h.db.GetShoppingItems(listID, sort)
	if dbError(w, err) {
		return
	}
	tags, err := h.db.GetTags()
	if dbError(w, err) {
		return
	}
	h.renderPartial(w, "shopping-items-list", map[string]interface{}{
		"ListID": listID,
		"Items":  items,
		"Tags":   tags,
		"Sort":   sort,
	})
}
