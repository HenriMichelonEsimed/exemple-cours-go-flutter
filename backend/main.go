package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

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

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("Encode error : %v", err)
	}
}

func healthUp(w http.ResponseWriter, r *http.Request) {
	reply(w, 200, map[string]string{"status" : "ok"})
}

func getIngredient(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 0 {
		http.Error(w, "invalid id", 400)
		return
	}
	if id != 1 {
		http.NotFound(w, r);
	}
	reply(w, 200, Ingredient{1, "Dragon Scale", "Scale from a fire dragon", "piece", 5})
}

func postIngredient(w http.ResponseWriter, r *http.Request) {
	var in IngredientRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid Ingredient data", 400)
		return
	}
	reply(w, 200, in)
}

func main()  {
    log.Println("Starting Potion Lab server")
    mux := http.NewServeMux()
    mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
    	_, _ = w.Write([]byte("Potion Lab API"))
    }) 
    mux.HandleFunc("GET /health/up", healthUp)
    mux.HandleFunc("GET /ingredients/{id}", getIngredient)
    mux.HandleFunc("POST /ingredients/", postIngredient)
    log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}



