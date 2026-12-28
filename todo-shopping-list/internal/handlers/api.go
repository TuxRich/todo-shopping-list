package handlers

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"todo-app/internal/database"

	"github.com/go-chi/chi/v5"
)

func jsonResponse(w http.ResponseWriter, data interface{}, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	jsonResponse(w, map[string]string{"error": msg}, status)
}

// jsonLookupError is lookupError for the JSON API.
func jsonLookupError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, "Not found", http.StatusNotFound)
		return true
	}
	jsonDBError(w, err)
	return true
}

// jsonDBError is dbError for the JSON API.
func jsonDBError(w http.ResponseWriter, err error) {
	if database.IsForeignKeyError(err) {
		jsonError(w, unknownIDMsg, http.StatusBadRequest)
		return
	}
	log.Printf("database error: %v", err)
	jsonError(w, err.Error(), http.StatusInternalServerError)
}

// normalizeDate rewrites a date or timestamp as the YYYY-MM-DD the edit form's
// date inputs need, keeping the day as written. A blank value becomes nil.
func normalizeDate(key string, date **string) error {
	if *date == nil {
		return nil
	}
	s := strings.Replace(strings.TrimSpace(**date), " ", "T", 1)
	if s == "" {
		*date = nil
		return nil
	}
	for _, layout := range []string{time.DateOnly, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			day := t.Format(time.DateOnly)
			*date = &day
			return nil
		}
	}
	return fmt.Errorf("%s must be a date (YYYY-MM-DD)", key)
}

// jsonPatch holds a decoded JSON object so updates can apply only the fields the
// client actually sent, leaving omitted columns untouched.
type jsonPatch struct {
	fields map[string]json.RawMessage
	err    error
}

func decodePatch(r *http.Request) (*jsonPatch, error) {
	var fields map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
		return nil, err
	}
	return &jsonPatch{fields: fields}, nil
}

// has reports whether the request body included key.
func (p *jsonPatch) has(key string) bool {
	_, ok := p.fields[key]
	return ok
}

// apply writes the field into dst if it was present in the request body.
// A JSON null clears a pointer destination, so nullable columns stay settable.
func (p *jsonPatch) apply(key string, dst interface{}) {
	raw, ok := p.fields[key]
	if !ok || p.err != nil {
		return
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		p.err = fmt.Errorf("invalid value for %q", key)
	}
}

// applyDate is apply for a date field, normalizing the value if it was sent.
func (p *jsonPatch) applyDate(key string, dst **string) {
	p.apply(key, dst)
	if p.has(key) && p.err == nil {
		p.err = normalizeDate(key, dst)
	}
}

const invalidStatusMsg = `status must be one of "todo", "in_progress", "done"`

// --- Todo Lists ---

func (h *Handler) apiGetTodoLists(w http.ResponseWriter, r *http.Request) {
	lists, err := h.db.GetTodoLists()
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if lists == nil {
		lists = []database.TodoList{}
	}
	jsonResponse(w, lists, http.StatusOK)
}

func (h *Handler) apiCreateTodoList(w http.ResponseWriter, r *http.Request) {
	var list database.TodoList
	if err := json.NewDecoder(r.Body).Decode(&list); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	list.Name = strings.TrimSpace(list.Name)
	if list.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if err := h.db.CreateTodoList(&list); err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, list, http.StatusCreated)
}

func (h *Handler) apiGetTodoList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	list, err := h.db.GetTodoList(id)
	if jsonLookupError(w, err) {
		return
	}
	jsonResponse(w, list, http.StatusOK)
}

func (h *Handler) apiUpdateTodoList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	patch, err := decodePatch(r)
	if err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	list, err := h.db.GetTodoList(id)
	if jsonLookupError(w, err) {
		return
	}
	patch.apply("name", &list.Name)
	patch.apply("category_id", &list.CategoryID)
	if patch.err != nil {
		jsonError(w, patch.err.Error(), http.StatusBadRequest)
		return
	}
	list.Name = strings.TrimSpace(list.Name)
	if list.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if err := h.db.UpdateTodoList(list); err != nil {
		jsonDBError(w, err)
		return
	}
	updated, err := h.db.GetTodoList(id)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, updated, http.StatusOK)
}

func (h *Handler) apiDeleteTodoList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.db.DeleteTodoList(id); err != nil {
		jsonDBError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) apiGetTodoItems(w http.ResponseWriter, r *http.Request) {
	listID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if _, err := h.db.GetTodoList(listID); jsonLookupError(w, err) {
		return
	}
	items, err := h.db.GetTodoItems(listID)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if items == nil {
		items = []database.TodoItem{}
	}
	jsonResponse(w, items, http.StatusOK)
}

func (h *Handler) apiCreateTodoItem(w http.ResponseWriter, r *http.Request) {
	listID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if _, err := h.db.GetTodoList(listID); jsonLookupError(w, err) {
		return
	}
	var body struct {
		database.TodoItem
		TagIDs []int64 `json:"tag_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	item := &body.TodoItem
	item.ListID = listID
	item.Title = strings.TrimSpace(item.Title)
	if item.Title == "" {
		jsonError(w, "Title is required", http.StatusBadRequest)
		return
	}
	if item.Status != "" && !database.ValidTodoStatus(item.Status) {
		jsonError(w, invalidStatusMsg, http.StatusBadRequest)
		return
	}
	if err := cmp.Or(
		normalizeDate("deadline", &item.Deadline),
		normalizeDate("date_start", &item.DateStart),
		normalizeDate("date_end", &item.DateEnd),
	); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.db.CreateTodoItemWithTags(item, body.TagIDs); err != nil {
		jsonDBError(w, err)
		return
	}
	created, err := h.db.GetTodoItem(item.ID)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, created, http.StatusCreated)
}

func (h *Handler) apiGetTodoItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	item, err := h.db.GetTodoItem(id)
	if jsonLookupError(w, err) {
		return
	}
	jsonResponse(w, item, http.StatusOK)
}

func (h *Handler) apiUpdateTodoItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	patch, err := decodePatch(r)
	if err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	item, err := h.db.GetTodoItem(id)
	if jsonLookupError(w, err) {
		return
	}
	patch.apply("title", &item.Title)
	patch.apply("description", &item.Description)
	patch.apply("status", &item.Status)
	patch.apply("completed", &item.Completed)
	patch.applyDate("deadline", &item.Deadline)
	patch.applyDate("date_start", &item.DateStart)
	patch.applyDate("date_end", &item.DateEnd)
	patch.apply("sort_order", &item.SortOrder)
	var tagIDs []int64
	patch.apply("tag_ids", &tagIDs)
	if patch.err != nil {
		jsonError(w, patch.err.Error(), http.StatusBadRequest)
		return
	}
	// status wins when both are sent; a bare completed flag is mapped onto it
	// so older clients that only know completed keep working.
	if patch.has("status") {
		if !database.ValidTodoStatus(item.Status) {
			jsonError(w, invalidStatusMsg, http.StatusBadRequest)
			return
		}
	} else if patch.has("completed") {
		item.SetCompleted(item.Completed)
	}
	item.Title = strings.TrimSpace(item.Title)
	if item.Title == "" {
		jsonError(w, "Title is required", http.StatusBadRequest)
		return
	}

	if patch.has("tag_ids") {
		err = h.db.UpdateTodoItemWithTags(item, tagIDs)
	} else {
		err = h.db.UpdateTodoItem(item)
	}
	if err != nil {
		jsonDBError(w, err)
		return
	}
	updated, err := h.db.GetTodoItem(id)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, updated, http.StatusOK)
}

func (h *Handler) apiDeleteTodoItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.db.DeleteTodoItem(id); err != nil {
		jsonDBError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Shopping Lists ---

func (h *Handler) apiGetShoppingLists(w http.ResponseWriter, r *http.Request) {
	lists, err := h.db.GetShoppingLists()
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if lists == nil {
		lists = []database.ShoppingList{}
	}
	jsonResponse(w, lists, http.StatusOK)
}

func (h *Handler) apiCreateShoppingList(w http.ResponseWriter, r *http.Request) {
	var list database.ShoppingList
	if err := json.NewDecoder(r.Body).Decode(&list); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	list.Name = strings.TrimSpace(list.Name)
	if list.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if err := h.db.CreateShoppingList(&list); err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, list, http.StatusCreated)
}

func (h *Handler) apiGetShoppingList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	list, err := h.db.GetShoppingList(id)
	if jsonLookupError(w, err) {
		return
	}
	jsonResponse(w, list, http.StatusOK)
}

func (h *Handler) apiUpdateShoppingList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	patch, err := decodePatch(r)
	if err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	list, err := h.db.GetShoppingList(id)
	if jsonLookupError(w, err) {
		return
	}
	patch.apply("name", &list.Name)
	patch.apply("category_id", &list.CategoryID)
	if patch.err != nil {
		jsonError(w, patch.err.Error(), http.StatusBadRequest)
		return
	}
	list.Name = strings.TrimSpace(list.Name)
	if list.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if err := h.db.UpdateShoppingList(list); err != nil {
		jsonDBError(w, err)
		return
	}
	updated, err := h.db.GetShoppingList(id)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, updated, http.StatusOK)
}

func (h *Handler) apiDeleteShoppingList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.db.DeleteShoppingList(id); err != nil {
		jsonDBError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) apiGetShoppingItems(w http.ResponseWriter, r *http.Request) {
	listID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	sort := r.URL.Query().Get("sort")
	if _, err := h.db.GetShoppingList(listID); jsonLookupError(w, err) {
		return
	}
	items, err := h.db.GetShoppingItems(listID, sort)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if items == nil {
		items = []database.ShoppingItem{}
	}
	jsonResponse(w, items, http.StatusOK)
}

func (h *Handler) apiCreateShoppingItem(w http.ResponseWriter, r *http.Request) {
	listID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if _, err := h.db.GetShoppingList(listID); jsonLookupError(w, err) {
		return
	}
	var body struct {
		database.ShoppingItem
		TagIDs []int64 `json:"tag_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	item := &body.ShoppingItem
	item.ListID = listID
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	item.Unit = strings.TrimSpace(item.Unit)

	existing, err := h.db.FindShoppingItemByName(listID, item.Name)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if existing != nil {
		if err := h.db.ReactivateShoppingItem(existing.ID, item.Quantity, item.Unit, item.CategoryID, body.TagIDs); err != nil {
			jsonDBError(w, err)
			return
		}
		reactivated, err := h.db.GetShoppingItem(existing.ID)
		if err != nil {
			jsonDBError(w, err)
			return
		}
		jsonResponse(w, reactivated, http.StatusOK)
		return
	}

	if item.Quantity < 1 {
		item.Quantity = 1
	}
	if err := h.db.CreateShoppingItemWithTags(item, body.TagIDs); err != nil {
		jsonDBError(w, err)
		return
	}
	created, err := h.db.GetShoppingItem(item.ID)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, created, http.StatusCreated)
}

func (h *Handler) apiGetShoppingItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	item, err := h.db.GetShoppingItem(id)
	if jsonLookupError(w, err) {
		return
	}
	jsonResponse(w, item, http.StatusOK)
}

func (h *Handler) apiUpdateShoppingItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	patch, err := decodePatch(r)
	if err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	item, err := h.db.GetShoppingItem(id)
	if jsonLookupError(w, err) {
		return
	}
	oldName := item.Name
	patch.apply("name", &item.Name)
	patch.apply("quantity", &item.Quantity)
	patch.apply("unit", &item.Unit)
	patch.apply("purchased", &item.Purchased)
	patch.apply("category_id", &item.CategoryID)
	patch.apply("sort_order", &item.SortOrder)
	var tagIDs []int64
	patch.apply("tag_ids", &tagIDs)
	if patch.err != nil {
		jsonError(w, patch.err.Error(), http.StatusBadRequest)
		return
	}
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if item.Name != oldName {
		existing, err := h.db.FindShoppingItemByName(item.ListID, item.Name)
		if err != nil {
			jsonDBError(w, err)
			return
		}
		if existing != nil && existing.ID != item.ID {
			jsonError(w, "An item with that name is already on the list", http.StatusConflict)
			return
		}
	}
	if item.Quantity < 1 {
		item.Quantity = 1
	}

	if patch.has("tag_ids") {
		err = h.db.UpdateShoppingItemWithTags(item, tagIDs)
	} else {
		err = h.db.UpdateShoppingItem(item)
	}
	if err != nil {
		jsonDBError(w, err)
		return
	}
	updated, err := h.db.GetShoppingItem(id)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, updated, http.StatusOK)
}

func (h *Handler) apiDeleteShoppingItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.db.DeleteShoppingItem(id); err != nil {
		jsonDBError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) apiSearchShoppingHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	results, err := h.db.SearchShoppingHistory(q)
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if results == nil {
		results = []database.ShoppingHistory{}
	}
	jsonResponse(w, results, http.StatusOK)
}

// --- Categories ---

func (h *Handler) apiGetCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.db.GetCategories()
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if cats == nil {
		cats = []database.Category{}
	}
	jsonResponse(w, cats, http.StatusOK)
}

func (h *Handler) apiCreateCategory(w http.ResponseWriter, r *http.Request) {
	var cat database.Category
	if err := json.NewDecoder(r.Body).Decode(&cat); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	cat.Name = strings.TrimSpace(cat.Name)
	if cat.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if cat.Color == "" {
		cat.Color = "#6366f1"
	}
	if cat.Icon == "" {
		cat.Icon = "📁"
	}
	if err := h.db.CreateCategory(&cat); err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, cat, http.StatusCreated)
}

func (h *Handler) apiGetCategory(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	cat, err := h.db.GetCategory(id)
	if jsonLookupError(w, err) {
		return
	}
	jsonResponse(w, cat, http.StatusOK)
}

func (h *Handler) apiUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	patch, err := decodePatch(r)
	if err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	cat, err := h.db.GetCategory(id)
	if jsonLookupError(w, err) {
		return
	}
	patch.apply("name", &cat.Name)
	patch.apply("color", &cat.Color)
	patch.apply("icon", &cat.Icon)
	if patch.err != nil {
		jsonError(w, patch.err.Error(), http.StatusBadRequest)
		return
	}
	cat.Name = strings.TrimSpace(cat.Name)
	if cat.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if err := h.db.UpdateCategory(cat); err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, cat, http.StatusOK)
}

func (h *Handler) apiDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.db.DeleteCategory(id); err != nil {
		jsonDBError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Tags ---

func (h *Handler) apiGetTags(w http.ResponseWriter, r *http.Request) {
	tags, err := h.db.GetTags()
	if err != nil {
		jsonDBError(w, err)
		return
	}
	if tags == nil {
		tags = []database.Tag{}
	}
	jsonResponse(w, tags, http.StatusOK)
}

func (h *Handler) apiCreateTag(w http.ResponseWriter, r *http.Request) {
	var tag database.Tag
	if err := json.NewDecoder(r.Body).Decode(&tag); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if tag.Color == "" {
		tag.Color = "#8b5cf6"
	}
	if err := h.db.CreateTag(&tag); err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, tag, http.StatusCreated)
}

func (h *Handler) apiGetTag(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	tag, err := h.db.GetTag(id)
	if jsonLookupError(w, err) {
		return
	}
	jsonResponse(w, tag, http.StatusOK)
}

func (h *Handler) apiUpdateTag(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	patch, err := decodePatch(r)
	if err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	tag, err := h.db.GetTag(id)
	if jsonLookupError(w, err) {
		return
	}
	patch.apply("name", &tag.Name)
	patch.apply("color", &tag.Color)
	if patch.err != nil {
		jsonError(w, patch.err.Error(), http.StatusBadRequest)
		return
	}
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" {
		jsonError(w, "Name is required", http.StatusBadRequest)
		return
	}
	if err := h.db.UpdateTag(tag); err != nil {
		jsonDBError(w, err)
		return
	}
	jsonResponse(w, tag, http.StatusOK)
}

func (h *Handler) apiDeleteTag(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.db.DeleteTag(id); err != nil {
		jsonDBError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
