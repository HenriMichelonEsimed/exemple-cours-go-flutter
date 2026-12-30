package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

//------------
func JSONReply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("Encode error : %v", err)
	}
}

func JSONDecode(w http.ResponseWriter,r *http.Request,v any) error { 
    return json.NewDecoder(r.Body).Decode(v) 
} 
func DecodeError(w http.ResponseWriter,err error) { 
	ResponseError(w,400,"invalid JSON") 
} 

func ResponseError(w http.ResponseWriter, status int, msg string) {
    JSONReply(w, status, map[string]string{"error":msg})
}

//------------
type Ingredient struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Unit        string      `json:"unit"`
	Rarity      int         `json:"rarity"`
}

type IngredientRequest struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Unit        string      `json:"unit"`
	Rarity      int         `json:"rarity"`
}

//------------
type IngredientStore struct {
	mu sync.RWMutex
	ingredients map[int64]Ingredient
	nextID int64
}

func newIngredientStore() *IngredientStore {
	return &IngredientStore{ingredients:make(map[int64]Ingredient),nextID:1}
}

func (s *IngredientStore) List(ctx context.Context) ([]Ingredient, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Ingredient, 0, len(s.ingredients))
	for _,in := range s.ingredients {
		out  = append(out, in)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *IngredientStore) GetByID(ctx context.Context, id int64) (Ingredient, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	in,ok := s.ingredients[id]
	if !ok {
		return Ingredient{}, ErrNotFound
	}
	return in,nil
}

func (s *IngredientStore) Create(ctx context.Context,in Ingredient) (Ingredient,error) { 
    s.mu.Lock() 
    defer s.mu.Unlock() 
    for _, existing := range s.ingredients { 
        if existing.Name == in.Name { return Ingredient{},ErrConflict } 
    } 
    in.ID = s.nextID 
    s.nextID++ 
    s.ingredients[in.ID] = in 
    return in,nil 
} 

func (s *IngredientStore) Update(ctx context.Context,in Ingredient) (Ingredient,error) { 
    s.mu.Lock() 
    defer s.mu.Unlock() 
    if _,ok := s.ingredients[in.ID]; !ok { return Ingredient{},ErrNotFound } 
    for id, existing := range s.ingredients { 
        if id != in.ID && existing.Name == in.Name { return Ingredient{},ErrConflict } 
    } 
    s.ingredients[in.ID] = in 
    return in,nil 
} 

func (s *IngredientStore) Delete(ctx context.Context,id int64) error { 
    s.mu.Lock() 
    defer s.mu.Unlock() 
    if _,ok := s.ingredients[id]; !ok { return ErrNotFound } 
    delete(s.ingredients,id) 
    return nil 
} 

//------------
type IngredientRepository interface {
	List(context.Context) ([]Ingredient, error)
	GetByID(context.Context, int64) (Ingredient, error)
	Create(context.Context, Ingredient) (Ingredient, error)
	Update(context.Context, Ingredient) (Ingredient, error)
	Delete(context.Context, int64) error
}

type IngredientHandler struct { 
	repo IngredientRepository
} 

func NewIngredientHandler(repo IngredientRepository) *IngredientHandler { 
    return &IngredientHandler{repo:repo} 
}

func ingredientError(w http.ResponseWriter,err error) { 
    switch { 
        case errors.Is(err,ErrNotFound): ResponseError(w,404,"ingredient not found") 
        case errors.Is(err,ErrConflict): ResponseError(w,409,"ingredient name already exists") 
        default: log.Print("ingredient operation failed"); ResponseError(w,500,"internal error") 
    } 
} 

func (h *IngredientHandler) List(w http.ResponseWriter, r *http.Request) {
	out,err := h.repo.List(r.Context())
	if err != nil {
		ingredientError(w, err)
		return
	}
	JSONReply(w, 200, out)
}


func ingredientID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 0 {
		ResponseError(w, 400, "invalid id")
		return 0, false
	}
	return id, true
}

func (h* IngredientHandler) Get(w http.ResponseWriter, r *http.Request) {
	id,ok := ingredientID(w, r)
	if !ok { return }
	out,err := h.repo.GetByID(r.Context(), id)
	if err != nil { 
		ingredientError(w, err)
		return
	}
	JSONReply(w, 200, out)
}

func validateIngredient(in *Ingredient) error { 
    in.Name = strings.TrimSpace(in.Name) 
    if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 { 
        return errors.New("name must contain 1-100 characters") 
    } 
    switch in.Unit { case "g","ml","piece": default: return errors.New("invalid unit") } 
    if in.Rarity < 1 || in.Rarity > 5 { return errors.New("rarity must be 1-5") } 
    return nil 
} 

func ingredientInput(w http.ResponseWriter, r *http.Request, id int64) (Ingredient, bool){
	var req *IngredientRequest
	if err := JSONDecode(w, r, &req); err != nil {
		DecodeError(w, err)
		return Ingredient{}, false
	}
	if req == nil {
		ResponseError(w, 400, "Incorrect JSON Object")
		return Ingredient{}, false
	}
	in := Ingredient{ID:id,Name:req.Name,Description:req.Description,Unit:req.Unit,Rarity:req.Rarity}
    if err := validateIngredient(&in); err != nil { 
    	ResponseError(w,400,err.Error()); 
    	return Ingredient{},false
    } 
	return in, true
}

func (h* IngredientHandler) Create(w http.ResponseWriter, r *http.Request) {
	in,ok := ingredientInput(w, r, 0)
	if !ok { return }
	out,err := h.repo.Create(r.Context(), in)
	if err != nil {
		ingredientError(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/ingredients/%d", out.ID))
	JSONReply(w, 201, out)
}

func (h* IngredientHandler) Update(w http.ResponseWriter, r *http.Request) {
	id,ok := ingredientID(w, r); if !ok { return }
	in,ok := ingredientInput(w,r, id); if !ok { return }
	out,err := h.repo.Update(r.Context(), in)
	if err != nil {
		ingredientError(w, err)
		return
	} 
	JSONReply(w, 200, out)
}

func (h* IngredientHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id,ok := ingredientID(w, r); if !ok { return }
	err := h.repo.Delete(r.Context(), id)
	if err != nil {
		ingredientError(w, err)
		return
	} 
	w.WriteHeader(204)
}

func IngredientRoutes(mux *http.ServeMux, h *IngredientHandler) {
	mux.HandleFunc("GET /ingredients", h.List)
    mux.HandleFunc("GET /ingredients/{id}",h.Get) 
    mux.HandleFunc("POST /ingredients",h.Create) 
    mux.HandleFunc("PUT /ingredients/{id}",h.Update) 
    mux.HandleFunc("DELETE /ingredients/{id}",h.Delete) 
}

//------------
func healthUp(w http.ResponseWriter, r *http.Request) {
	JSONReply(w, 200, map[string]string{"status" : "ok"})
}

func main()  {
    log.Println("Starting Potion Lab server")
    mux := http.NewServeMux()
    mux.HandleFunc("GET /health/up", healthUp)
    IngredientRoutes(mux, NewIngredientHandler(newIngredientStore()))
    log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}



