# Potion Lab — Fil rouge du live coding (partie 1)

## 1. Objectif et périmètre

Potion Lab est le catalogue d'ingrédients d'un laboratoire d'alchimie. 
L'utilisateur pourra consulter, créer, modifier et supprimer des ingrédients depuis une application Flutter. 
Dans un second temps, l'accès à l'API et à l'application sera soumis à authentification.

**Une seule entité du CRUD métier :** `Ingredient`. Les tables de comptes, refresh tokens et échecs de connexion servent uniquement à l'authentification.

À la fin de la partie 1 :

- Backend Go 1.26, `net/http` et `http.ServeMux`, aucun framework web.
- PostgreSQL 18 et `pgx/v5`, SQL explicite, sans ORM.
- Client Flutter : liste, détail, formulaire de création/modification, suppression, connexion, profil et déconnexion.
- Architecture du projet `backend/`, `frontend/`, `docker/`, avec configuration commune à la racine.
- CRUD d'abord en mémoire, puis persistant.
- Authentification JWT, rotation des refresh tokens, révocation, rate limiting, arrêt propre.
- Tests HTTP, tests de validation, démonstrations de bout en bout.

Hors périmètre : grimoires, potions, relations OneToMany/ManyToMany, stock et quantités, rôles, inscription publique, pagination, déploiement en production. 
Le catalogue est partagé entre tous les utilisateurs connectés aucune notion de propriétaire à ce stade (auth en dernier).

## 2. Planning

| Séance | Bloc | Sujet | Livrable à démontrer | Tag Git |
|---:|---|---|---|---|
| 01 | A — Go | HTTP, routing, JSON | Première API | `part1-01` |
| 02 | A — Go | CRUD en mémoire | 5 opérations REST | `part1-02` |
| 03 | A — Go | Architecture, config, middleware | API structurée | `part1-03` |
| 04 | A — Go | PostgreSQL, repository | CRUD persistant | `part1-04` |
| 05 | A — Go | Services, erreurs, tests | Contrat HTTP stabilisé | `part1-05` |
| 06 | B — Flutter | Dart, HTTP, affichage | Liste réelle des ingrédients | `part1-06` |
| 07 | B — Flutter | Détail et formulaires | CRUD depuis le client | `part1-07` |
| 08 | B — Flutter | Architecture du client | Client maintenable et testé | `part1-08` |
| 09 | C — Go | Contextes, concurrence, shutdown | Arrêt propre de l'API | `part1-09` |
| 10 | C — Go | Comptes, bcrypt, JWT | API protégée | `part1-10` |
| 11 | C — Go | Sessions, rotation, protections | Authentification complète | `part1-11` |
| 12 | D — Flutter | Login, access token | CRUD authentifié | `part1-12` |
| 13 | D — Flutter | Refresh, stockage, session | Application complète | `part1-13` |

**Total : 26 h, 13 séances × 120 min** (16 h Go, 10 h Flutter).

**Points de bascule :** 
après la séance 05, développer le client sans authentification
après la séance 08, retourner au backend
après la séance 11, adapter le client qui reçoit maintenant des 401 (exigence d'un token)

## 3. Préparation de l'environnement

Voir README.md


### 3.1. Règle de progression Git

Un dépôt unique

```bash
mkdir -p potionlab/{backend,frontend,docker}
cd potionlab
git init
cd backend
go mod init backend
cd ..
```

Le nom du module `backend` : on utilisera `backend/internal/...`.

À la racine, créer `.gitignore` (Flutter ajoutera également le sien) :

```gitignore
.env
!.env.example
backend/bin/
backend/tmp/
frontend/.dart_tool/
frontend/build/
```

```bash
git add .
git commit -m "Initialize repo"
git tag part1-00
```

À la fin de chaque séance, exécuter les vérifications, commit puis tag. Exemple pour la séance 01 :

```bash
git add .
git commit -m "S01: first HTTP and JSON endpoints"
git tag part1-01
```

Pour reprendre un jalon de secours sans détruire le travail courant : `git switch -c reprise-s05 part1-05` (utiliser un nom de branche libre).

## 4. Contrat du projet

### 4.1. Entité Ingredient

```go
type Ingredient struct {
    ID          int64  `json:"id"`
    Name        string `json:"name"`
    Description string `json:"description"`
    Unit        string `json:"unit"`
    Rarity      int    `json:"rarity"`
}
```

| Champ JSON | Type | Règle |
|---|---|---|
| id | entier positif | généré par le stockage, immuable |
| name | chaîne | trim des espaces, 1 à 100 caractères Unicode, unique (sensible à la casse) |
| description | chaîne | facultative, vide par défaut |
| unit | chaîne | `g`, `ml`, `piece` |
| rarity | entier | 1 à 5 inclus |

Pour rester KISS, l'unicité est sensible à la casse ; `Moonflower` et `moonflower` sont distincts. La même règle s'applique en mémoire et dans PostgreSQL. La validation Go compte les caractères avec `utf8.RuneCountInString`, et PostgreSQL utilise `char_length`. Le catalogue n'a pas de quantité de stock ; la quantité d'un ingrédient dans une recette appartiendra à la future table d'association.

Jeu de données (identifiants attribués à l'insertion) :

| name | description | unit | rarity |
|---|---|---|---:|
| Dragon Scale | Scale from a fire dragon | piece | 5 |
| Moonflower | Petals harvested at midnight | g | 3 |
| Phoenix Feather | Feather from a mythical bird | piece | 5 |
| Mandrake Root | Root from the enchanted forest | g | 2 |
| Troll Blood | Vial from a cave troll | ml | 4 |
| Crystal Dust | Powdered magic crystal | g | 1 |

### 4.2. Contrat HTTP du CRUD (stable à partir de S02)

| Méthode | Route | Succès | Principales erreurs |
|---|---|---|---|
| GET | /ingredients | 200 + tableau | 500 |
| GET | /ingredients/{id} | 200 + objet | 400, 404 |
| POST | /ingredients | 201 + objet, Location | 400, 409 |
| PUT | /ingredients/{id} | 200 + objet | 400, 404, 409 |
| DELETE | /ingredients/{id} | 204, sans body | 400, 404 |

- Les lectures sont triées par identifiant croissant ; la liste vide est `[]`, jamais `null`.
- Les entrées POST/PUT ne contiennent pas d'identifiant. PUT remplace tous les champs modifiables ; ce n'est pas PATCH.
- Le serveur répond en JSON aux succès avec contenu et aux erreurs applicatives. Les erreurs automatiques du routeur (route inexistante, méthode interdite) peuvent rester en texte à ce stade.
- `Content-Type: application/json` pour les requêtes avec corps ; `Accept: application/json` recommandé.
- JSON invalide : 400 ; type de contenu non supporté : 415 ; corps dépassant 1 Mio : 413 (à partir de S03).
- À partir de S10, 401 si l'authentification manque ou échoue ; à partir de S11, 429 pour le rate limiting sur les routes d'authentification.

Exemple de création :

```http
POST /ingredients HTTP/1.1
Content-Type: application/json

{"name":"Moonflower","description":"Petals harvested at midnight","unit":"g","rarity":3}
```

```http
HTTP/1.1 201 Created
Content-Type: application/json
Location: /ingredients/1

{"id":1,"name":"Moonflower","description":"Petals harvested at midnight","unit":"g","rarity":3}
```

Erreur applicative :

```json
{"error":"ingredient not found"}
```

### 4.3. Contrat d'authentification final

On reprend **le protocole réel du template** : login et refresh retournent les tokens dans les en-têtes HTTP, pas dans un objet JSON. C'est une précision par rapport au premier déroulé proposé. Garder backend et Flutter alignés sur ce choix.

| Méthode | Route | Entrée | Succès |
|---|---|---|---|
| GET | /health/up | publique | 200 + JSON status, uptime |
| GET | /health/db | publique | 200 + JSON status/database ; 503 si indisponible |
| POST | /auth/login | JSON username/password | 200, Authorization + X-Refresh-Token |
| POST | /auth/refresh | X-Refresh-Token | 200, nouvelle paire dans les en-têtes |
| POST | /auth/logout | X-Refresh-Token | 204 |
| GET | /auth/profile | Authorization: Bearer … | 200 + JSON id, username, expires_at |
| CRUD | /ingredients… | Authorization: Bearer … | même contrat CRUD |

S10 : login retourne seulement Authorization ; le refresh token arrive en S11. Les réponses contenant des tokens portent `Cache-Control: no-store`. Les opérations d'authentification sensibles et les requêtes authentifiées utilisent HTTPS hors développement local. Ne jamais journaliser les tokens, secrets, mots de passe ou corps de login.

### 4.4. Architecture et dépendances cibles

```text
Flutter (pages, widgets, services HTTP)
             |
             | HTTP / JSON
             v
Go : Server -> Router -> Middlewares -> Handlers -> Services
                                                     |
                                                     v
                                                Repositories
                                                     |
                                                     v
                                                  PostgreSQL
```

Un handler traite HTTP, un service traite le métier, un repository traite SQL. Les dépendances sont assemblées dans `cmd/api/main.go` : pas de singleton serveur, pas d'ORM, pas de conteneur d'injection.

L'arborescence finale complète est en annexe A.

---

# Bloc A — Backend Go fonctionnel (10 h)

## Séance 01 — HTTP, routing et JSON

**Objectif :** démarrer un serveur avec la bibliothèque standard, comprendre requête, réponse, méthode, URL, header, body et code de statut.

| Min | Étape | Action |
|---:|---|---|
| 00–10 | 1.1 | Initialiser le monorepo et le module |
| 10–30 | 1.2 | Premier serveur HTTP |
| 30–50 | 1.3 | Routing explicite et health check |
| 50–75 | 1.4 | Modèle Ingredient et JSON |
| 75–100 | 1.5 | Décoder un POST |
| 100–120 | 1.6 | Tester et taguer |

### 1.1–1.2 — Premier programme

Créer `backend/main.go`.

```go
package main

import (
    "log"
    "net/http"
)

func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
        _, _ = w.Write([]byte("Potion Lab API"))
    })
    log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
```

Depuis la racine : `(cd backend && go run .)`. Dans un deuxième terminal : `curl -i http://127.0.0.1:8080/`.

Expliquer imports, fonctions, pointeur `*http.Request`, interface `http.ResponseWriter`, et `http.HandlerFunc`.

### 1.3 — Routing

- Extraire des fonctions `healthUp` et `getIngredient`.
- Enregistrer `GET /health/up` et `GET /ingredients/{id}`.
- Montrer `r.PathValue("id")`, la conversion `strconv.ParseInt(..., 10, 64)`, une URL inconnue (404) et une méthode invalide (405).
- Le handler de health retourne temporairement `{"status":"ok"}`.

### 1.4 — Structures et sérialisation

Déclarer `Ingredient` dans le même fichier (cf. contrat). Retourner un objet statique pour l'identifiant 1 : Dragon Scale. Retourner 404 pour les autres identifiants.

```go
w.Header().Set("Content-Type", "application/json")
if err := json.NewEncoder(w).Encode(ingredient); err != nil {
    log.Printf("encode ingredient: %v", err)
}
```

Faire constater que les champs exportés et les tags JSON déterminent les noms sérialisés. Ne pas ajouter de couche service à ce stade.

### 1.5 — Lire un corps JSON

Créer une structure temporaire d'entrée sans ID : Name, Description, Unit, Rarity, mêmes tags que le modèle. Ajouter `POST /ingredients` ; pour cette séance seulement, retourner les données décodées avec 200, sans stockage. Expliquer le pointeur passé à Decode.

```go
var input IngredientRequest
if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
    http.Error(w, "invalid JSON", http.StatusBadRequest)
    return
}
// Retourner input au format JSON (écho provisoire).
```

### 1.6 — Démonstration et vérification

```bash
curl -i http://127.0.0.1:8080/health/up
curl -i http://127.0.0.1:8080/ingredients/1
curl -i http://127.0.0.1:8080/ingredients/42
curl -i -X POST http://127.0.0.1:8080/ingredients \
  -H 'Content-Type: application/json' \
  -d '{"name":"Moonflower","unit":"g","rarity":3}'
curl -i -X POST http://127.0.0.1:8080/ingredients \
  -H 'Content-Type: application/json' -d '{'
curl -i -X PATCH http://127.0.0.1:8080/ingredients/1
```

**Attendus :** 200 pour l'ingrédient 1, 404 pour 42, 200 pour l'écho, 400 JSON invalide, 405 pour PATCH.

**Jalon :** `part1-01`. Backend compilable, aucun stockage. Fichiers : `backend/go.mod`, `backend/main.go`.

---

## Séance 02 — CRUD en mémoire

**Objectif :** faire évoluer les routes existantes, pas créer un exemple jetable. Introduire maps, slices, méthodes, mutex et validation.

| Min | Étape | Action |
|---:|---|---|
| 00–15 | 2.1 | Stockage et identifiants |
| 15–35 | 2.2 | GET liste et détail |
| 35–55 | 2.3 | POST et Location |
| 55–80 | 2.4 | PUT et DELETE |
| 80–100 | 2.5 | Validation et erreurs |
| 100–120 | 2.6 | Concurrence, tests, tag |

### 2.1–2.2 — Stockage et lecture

Remplacer la donnée statique par une map. Montrer d'abord le principe, mais ne pas exécuter de test concurrent tant que le mutex n'est pas en place.

```go
type IngredientStore struct {
    mu          sync.RWMutex
    ingredients map[int64]Ingredient
    nextID      int64
}

func NewIngredientStore() *IngredientStore {
    return &IngredientStore{
        ingredients: make(map[int64]Ingredient),
        nextID: 1,
    }
}
```

Créer `List` et `GetByID`. List retourne une slice initialisée de longueur 0, copie les valeurs et trie par ID avec `sort.Slice`. L'ordre d'itération d'une map ne doit pas devenir l'ordre de l'API.

### 2.3–2.4 — CRUD complet

- POST : convertir le DTO en modèle, attribuer l'identifiant dans le store, retourner 201 et `Location: /ingredients/<id>`.
- PUT : valider l'identifiant de l'URL, remplacer les champs seulement si l'objet existe.
- DELETE : supprimer uniquement s'il existe, retourner 204 sans écrire de corps.
- Introduire les erreurs sentinelles `ErrNotFound` et `ErrConflict`.

### 2.5 — Validation

Créer une fonction `validateIngredient` (déplacée plus tard dans Services) : trim Unicode, nom non vide et longueur, unité, rareté. Vérifier les doublons en mémoire, hors de la validation de forme. Lors d'un PUT, exclure l'objet en cours de la recherche de doublons.

Créer une petite fonction de réponse JSON/erreur ; introduire 400, 404, 409, 500.

### 2.6 — Accès concurrents

Présenter le modèle de concurrence de net/http. Les méthodes de lecture utilisent `RLock/RUnlock`, celles de création, mise à jour et suppression `Lock/Unlock`. Vérification de l'unicité + mutation + incrément de l'ID doivent être dans la même section critique. Ne jamais conserver le verrou pendant une écriture réseau.

```go
func (s *IngredientStore) Create(in Ingredient) (Ingredient, error) {
    s.mu.Lock()
    defer s.mu.Unlock()
    for _, existing := range s.ingredients {
        if existing.Name == in.Name {
            return Ingredient{}, ErrConflict
        }
    }
    in.ID = s.nextID
    s.nextID++
    s.ingredients[in.ID] = in
    return in, nil
}
```

Puis créer un test de création concurrente dans `backend/main_test.go`, vérifier les ID uniques et la non-duplication, lancer `(cd backend && go test -race ./...)` si la plateforme supporte le race detector.

**Démonstration :** utiliser le script de test CRUD de l'annexe B ; redémarrer et constater la perte des données.

**Jalon :** `part1-02`. Les cinq routes sont fonctionnelles ; elles resteront présentes jusqu'à la fin du projet.

---

## Séance 03 — Architecture, configuration, middleware

**Objectif :** refactorer sans changer le comportement métier ni les URL.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 3.1 | Déplacer les fichiers dans les packages |
| 20–40 | 3.2 | Encapsuler http.Server |
| 40–55 | 3.3 | Router, handlers et constructeurs |
| 55–80 | 3.4 | Utilitaires HTTP robustes |
| 80–100 | 3.5 | Config racine .env |
| 100–120 | 3.6 | Logging, vérification, tag |

### 3.1–3.3 — Découpage progressif

```text
backend/
├── cmd/api/main.go
├── internal/
│   ├── api/{server.go,routes.go}
│   ├── api/handlers/{health.go,ingredient.go}
│   ├── api/middlewares/logging.go
│   ├── config/config.go
│   ├── model/ingredient.go
│   ├── store/ingredient.go
│   └── utils/utils.go
└── go.mod
```

Déplacer le store, les erreurs associées et les modèles. Déplacer les handlers : `IngredientHandler` possède un pointeur vers le store, instancié par constructeur. `routes.go` rassemble les routes, `server.go` construit/encapsule le serveur, et `main.go` assemble les composants. Déplacer le test du store avec lui.

```go
type Server struct { http *http.Server }

// Dans NewServer(address, router) :
srv := &http.Server{
    Addr:              address,
    Handler:           router,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       10 * time.Second,
    WriteTimeout:      15 * time.Second,
    IdleTimeout:       60 * time.Second,
    MaxHeaderBytes:    1 << 20,
}
```

Ces timeouts corrigent l'absence de bornes explicites dans le template. Expliquer pourquoi le point d'entrée doit conserver seulement l'assemblage.

Nouvelle commande : `(cd backend && go run ./cmd/api)`.

### 3.4 — JSON homogène et strict

Dans `utils/utils.go`, une seule fonction de décodage. Pré-encoder les petites réponses avant d'écrire le statut pour pouvoir traiter un échec de sérialisation avant l'envoi des headers.

```go
func JSONEncode(w http.ResponseWriter, status int, v any) error {
    data, err := json.Marshal(v)
    if err != nil {
        return fmt.Errorf("marshal response: %w", err)
    }
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    if _, err := w.Write(data); err != nil {
        // La réponse est déjà engagée : journaliser, ne pas réécrire un statut.
        log.Printf("write response: %v", err)
    }
    return nil
}

func JSONDecode(w http.ResponseWriter, r *http.Request, dst any) error {
    r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
    dec := json.NewDecoder(r.Body)
    dec.DisallowUnknownFields()
    if err := dec.Decode(dst); err != nil {
        return err
    }
    var extra json.RawMessage
    if err := dec.Decode(&extra); err != io.EOF {
        if err == nil {
            return errors.New("expected a single JSON value")
        }
        return err
    }
    return nil
}
```

Au niveau des handlers, vérifier le type de contenu avec `mime.ParseMediaType` (accepter `application/json; charset=utf-8`), rejeter `null` pour un DTO objet (par exemple décoder vers un pointeur puis vérifier nil), mapper `*http.MaxBytesError` à 413. Les autres erreurs de décodage deviennent 400. La validation métier contrôle les champs requis. Gérer les erreurs de marshal en 500 avant engagement de la réponse ; ne pas appeler deux fois WriteHeader. 204 et autres réponses sans contenu ont leur propre chemin.

### 3.5 — Configuration

Mettre `.env.example` **à la racine**, comme dans le template :

```dotenv
HTTP_ADDRESS=127.0.0.1:8080
POSTGRES_DB=potionlab
POSTGRES_USER=potionlab
POSTGRES_PASSWORD=
POSTGRES_HOST=localhost
POSTGRES_PORT=5432
JWT_SECRET=
CORS_ORIGIN=
```

```bash
cp .env.example .env
cd backend
go get github.com/joho/godotenv@v1.5.1
```

`config.Load() (*Config, error)` charge `../.env` depuis backend, sans écraser les variables de l'environnement. Documenter le répertoire de travail. Ignorer seulement le fichier absent, pas un fichier invalide. Valider HTTP_ADDRESS dès maintenant ; PostgreSQL en S04, JWT en S10. Éviter les valeurs de repli silencieuses pour les paramètres obligatoires. Tester `HTTP_ADDRESS=127.0.0.1:9000 go run ./cmd/api` puis rétablir 8080.

### 3.6 — Logger

```go
func RequestLogger(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        next.ServeHTTP(w, r)
        slog.Info("request", "method", r.Method, "path", r.URL.Path,
            "duration", time.Since(start))
    })
}
```

Composer `middlewares.RequestLogger(mux)`. Expliquer closure et interface. Enrichissement possible : wrapper de ResponseWriter pour le code d'état (gérer 200 implicite et préserver les interfaces nécessaires aux comportements utilisés). Ne pas loguer les en-têtes d'authentification ni le body.

**Vérification :** rejouer les tests CRUD, un JSON avec plusieurs objets, un champ `id` inconnu, une taille excessive et une route inconnue.

**Jalon :** `part1-03`.

---

## Séance 04 — PostgreSQL et persistance

**Objectif :** faire disparaître le stockage temporaire tout en conservant exactement l'API HTTP.

| Min | Étape | Action |
|---:|---|---|
| 00–15 | 4.1 | Docker Compose et PostgreSQL |
| 15–30 | 4.2 | Migration Ingredient et données |
| 30–50 | 4.3 | Config DB et pool de connexions |
| 50–80 | 4.4 | Repository List/Get/Create |
| 80–105 | 4.5 | Update/Delete et intégration |
| 105–120 | 4.6 | Health DB et test de persistance |

### 4.1 — Infrastructure

Créer `docker/compose.yaml` (même organisation que le template) :

```yaml
name: potionlab
services:
  postgres:
    image: postgres:18.0
    environment:
      POSTGRES_DB: ${POSTGRES_DB:?required}
      POSTGRES_USER: ${POSTGRES_USER:?required}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?required}
    ports:
      - "127.0.0.1:${POSTGRES_PORT:-5432}:5432"
    volumes:
      - postgres-data:/var/lib/postgresql
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U $${POSTGRES_USER} -d $${POSTGRES_DB}"]
      interval: 5s
      timeout: 5s
      retries: 12
volumes:
  postgres-data:
```

Renseigner POSTGRES_PASSWORD dans le fichier .env local avec un secret de développement propre au poste. Aucun secret dans Git.

Depuis la racine :

```bash
docker compose --env-file .env -f docker/compose.yaml up -d --wait
docker compose --env-file .env -f docker/compose.yaml ps
```

Le volume conserve les données. Ne pas utiliser `down -v` en démonstration sauf remise à zéro explicitement souhaitée.

### 4.2 — Migration SQL

`backend/migrations/0001_ingredient.sql` :

```sql
CREATE TABLE ingredient (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    unit TEXT NOT NULL,
    rarity SMALLINT NOT NULL,
    CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    CHECK (unit IN ('g', 'ml', 'piece')),
    CHECK (rarity BETWEEN 1 AND 5)
);
```

Le service sera responsable de la normalisation Unicode ; le CHECK SQL offre une protection supplémentaire au niveau de la base. Expliquer clés primaires, contraintes, types et double niveau de validation.

Appliquer les migrations une seule fois, dans l'ordre. Pour cette partie, pas de framework de migrations ; garder le suivi dans le README. Commande depuis la racine, robuste quelle que soit la valeur du nom de base dans .env :

```bash
docker compose --env-file .env -f docker/compose.yaml exec -T postgres \
  sh -c 'psql -v ON_ERROR_STOP=1 --single-transaction -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  < backend/migrations/0001_ingredient.sql
```

Facultatif : saisir les ingrédients de démonstration via l'API une fois le repository branché, ou préparer `backend/seeds/ingredients.sql`, non exécuté en production.

### 4.3 — Connexion et pool

```bash
cd backend
go get github.com/jackc/pgx/v5/pgxpool@v5.12.0
```

Dans config, valider DB, hôte, utilisateur, port, mot de passe ; produire le DSN avec `net/url.URL`, `url.UserPassword`, `net.JoinHostPort` (pas une concaténation). Exemple pour la base locale :

```go
u := url.URL{
    Scheme: "postgres",
    User:   url.UserPassword(dbUser, dbPassword),
    Host:   net.JoinHostPort(dbHost, dbPort),
    Path:   "/" + dbName, // nom simple contrôlé dans ce projet
}
q := u.Query()
q.Set("sslmode", "disable") // uniquement développement local Docker
u.RawQuery = q.Encode()
dsn := u.String()
```

Ne pas journaliser le DSN. Hors environnement local, configurer TLS correctement, p. ex. sslmode=verify-full avec CA adaptée.

Créer `internal/db/db.go` avec `Connect(ctx,cfg)`, `Close()`, `Ping(ctx)` et `DB.Ingredients`. `pgxpool.New`, puis Ping avec timeout de 5 s ; fermer le pool en cas d'échec. Ne pas créer une connexion pour chaque requête.

### 4.4–4.5 — Repository

Créer `internal/db/repositories/ingredient.go` :

```go
type IngredientRepository struct {
    pool *pgxpool.Pool
}

// Méthodes à implémenter : List, GetByID, Create, Update, Delete.
// Signatures détaillées dans l’interface de la séance 05.
```

Implémenter les cinq méthodes (signatures en S05). Construire les requêtes de référence :

```sql
SELECT id, name, description, unit, rarity FROM ingredient ORDER BY id;
SELECT id, name, description, unit, rarity FROM ingredient WHERE id = $1;
INSERT INTO ingredient (name, description, unit, rarity)
VALUES ($1, $2, $3, $4) RETURNING id, name, description, unit, rarity;
UPDATE ingredient SET name=$2, description=$3, unit=$4, rarity=$5
WHERE id=$1 RETURNING id, name, description, unit, rarity;
DELETE FROM ingredient WHERE id=$1;
```

Pour List : `Query`, `defer rows.Close()`, boucle `rows.Next()`, `Scan`, puis `rows.Err()` ; retourner [] sur une liste vide. Pour Get/Create/Update : `QueryRow(...).Scan(...)`. Pour Delete : `Exec`, `RowsAffected()`.

Transformer `pgx.ErrNoRows` et zéro ligne supprimée en `model.ErrNotFound`. Utiliser `errors.As` vers `*pgconn.PgError` pour reconnaître l'unicité (SQLSTATE 23505) et retourner `model.ErrConflict`. Pas de SELECT préalable pour garantir l'unicité : la contrainte SQL est la source de vérité.

Modifier les handlers pour recevoir le repository, propager `r.Context()`, conserver la validation déjà écrite. Supprimer le package store et ses tests spécifiques (les tests de comportement CRUD sont conservés). Les erreurs SQL inconnues restent internes.

### 4.6 — Health check

Ajouter `GET /health/db`, Ping avec timeout de 2 s. Réponse 200 `{"status":"ok","database":"up"}`, ou 503 `{"status":"unavailable","database":"down"}`. Ne pas exposer le DSN, les erreurs PostgreSQL, les détails du pool ni la topologie. La route /health/up teste le processus, pas la base.

**Démonstration :** créer des données, redémarrer l'API et vérifier leur présence ; arrêter PostgreSQL avec `docker compose ... stop postgres`, vérifier 503, puis le relancer. Redémarrer le backend si nécessaire.

**Jalon :** `part1-04`. Fichiers ajoutés : db.go, repositories/ingredient.go, model/errors.go, migrations/0001_ingredient.sql, docker/compose.yaml.

---

## Séance 05 — Services, erreurs et tests

**Objectif :** stabiliser le backend avant le développement de Flutter.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 5.1 | Introduire IngredientService |
| 20–40 | 5.2 | Règles métier |
| 40–55 | 5.3 | DTO indépendants |
| 55–80 | 5.4 | Erreurs métier et mapping HTTP |
| 80–100 | 5.5 | Interfaces et injection |
| 100–120 | 5.6 | Tests, CORS si Web, tag |

### 5.1–5.3 — Couche métier

Créer `internal/services/ingredient.go` et `health.go`. Sortir les validations du handler. Health possède la date de démarrage et un accès limité à l'état de la DB ; /health/up renvoie uptime.

Définir un DTO d'entrée dans le handler (Name, Description, Unit, Rarity, tags JSON), convertir vers modèle ou structure d'entrée du service. L'identifiant vient exclusivement du stockage (POST) ou de l'URL (PUT). Ne pas multiplier les modèles de sortie tant qu'ils ont les mêmes champs.

### 5.4 — Erreurs

```go
type ValidationError struct { Message string }
func (e *ValidationError) Error() string { return e.Message }
```

Utiliser `errors.Is` pour les sentinelles et `errors.As` pour ValidationError. Créer `services/errors.go` si nécessaire.

| Origine | HTTP | Message exposé |
|---|---:|---|
| ValidationError | 400 | motif compréhensible |
| model.ErrNotFound | 404 | ingredient not found |
| model.ErrConflict | 409 | ingredient name already exists |
| Autres erreurs | 500 | internal error |

Journaliser le détail côté serveur uniquement, sans données sensibles. Le service peut encapsuler les erreurs avec `fmt.Errorf("create ingredient: %w", err)`.

### 5.5 — Interface au niveau du service

```go
type IngredientRepository interface {
    List(context.Context) ([]model.Ingredient, error)
    GetByID(context.Context, int64) (model.Ingredient, error)
    Create(context.Context, model.Ingredient) (model.Ingredient, error)
    Update(context.Context, model.Ingredient) (model.Ingredient, error)
    Delete(context.Context, int64) error
}

type IngredientService struct {
    repo IngredientRepository
}
```

Placer l'interface dans le package consommateur `services`. Le repository concret satisfait implicitement le contrat. Injecter le service au handler. `cmd/api/main.go` crée config, DB, services, router et serveur.

### 5.6 — Tests et contrat prêt pour Flutter

Pour tester le service : un faux repository (implémentation concise dans un fichier _test.go), cas valide, nom vide, rareté hors bornes, unité invalide, doublon simulé. Pour le handler : `httptest.NewRequest`, `httptest.NewRecorder`, appeler le mux afin que `PathValue` soit correctement renseigné.

```go
req := httptest.NewRequest(http.MethodGet, "/ingredients/42", nil)
res := httptest.NewRecorder()
mux.ServeHTTP(res, req)
if res.Code != http.StatusNotFound {
    t.Fatalf("want 404, got %d", res.Code)
}
```

Tester également tableau vide, 201 + Location, 204 sans body et erreurs ne contenant pas de détail SQL.

Pour Flutter Web seulement : préparer le middleware CORS décrit en annexe C ; fixer le port Chrome à 8081. Il doit être extérieur au routeur, traiter OPTIONS avant l'authentification et n'autoriser que l'origine configurée.

```bash
(cd backend && go fmt ./... && go mod tidy && go vet ./... && go test ./...)
```

**Jalon :** `part1-05`. API stabilisée, PostgreSQL opérationnel, cinq routes CRUD testées. C'est maintenant que l'on passe à Flutter.

# Bloc B — Flutter sans authentification (6 h)

## Séance 06 — Première application et lecture de l'API

**Objectif :** afficher de vraies données du backend, pas une liste statique de démonstration.

| Min | Étape | Action |
|---:|---|---|
| 00–15 | 6.1 | Initialiser Flutter dans frontend/ |
| 15–35 | 6.2 | Dart, widgets, layout |
| 35–55 | 6.3 | Modèle Ingredient et JSON |
| 55–80 | 6.4 | Premier service HTTP |
| 80–105 | 6.5 | FutureBuilder et liste |
| 105–120 | 6.6 | États, test et tag |

### 6.1 — Initialisation

Depuis la racine :

```bash
cd frontend
rm -f .gitkeep
flutter create --project-name potionlab .
flutter pub add http
flutter devices
flutter run -d linux --dart-define=API_BASE_URL=http://127.0.0.1:8080
```

Remplacer `linux` par l'identifiant de la cible desktop disponible. Pour Chrome : `flutter run -d chrome --web-port=8081 --dart-define=API_BASE_URL=http://127.0.0.1:8080`. L'origine du navigateur (p. ex. http://localhost:8081) doit correspondre exactement à CORS_ORIGIN côté backend, cf. annexe C.

S'assurer que PostgreSQL et l'API sont démarrés ; peupler le catalogue (annexe B). Montrer le hot reload sur une modification d'interface.

### 6.2 — Premier écran

Remplacer le compteur de l'application par :

- `MaterialApp`, thème Material 3, `Scaffold`, `AppBar` « Potion Lab ».
- Une liste d'ingrédients avec `ListTile` : nom, unité, rareté (1 à 5 étoiles ou indicateur numérique).
- Des widgets simples, pas de package de state management à ce stade.

Expliquer Dart : classes, constructeur, null safety, `final` et `const`, déclarations et imports, structures `List` et `Map`. Rappeler la différence entre le modèle de données et un widget.

### 6.3 — Modèle Dart

Créer `lib/models/ingredient.dart` :

```dart
class Ingredient {
  final int id;
  final String name;
  final String description;
  final String unit;
  final int rarity;

  const Ingredient({
    required this.id,
    required this.name,
    required this.description,
    required this.unit,
    required this.rarity,
  });

  factory Ingredient.fromJson(Map<String, dynamic> json) => Ingredient(
    id: json['id'] as int,
    name: json['name'] as String,
    description: json['description'] as String,
    unit: json['unit'] as String,
    rarity: json['rarity'] as int,
  );

  Map<String, dynamic> toRequestJson() => {
    'name': name,
    'description': description,
    'unit': unit,
    'rarity': rarity,
  };
}
```

Expliquer pourquoi le JSON envoyé en POST/PUT ne contient pas id et pourquoi fromJson peut échouer si le contrat change.

### 6.4 — HTTP asynchrone

Créer `lib/consts.dart` :

```dart
const apiBaseUrl = String.fromEnvironment(
  'API_BASE_URL',
  defaultValue: 'http://127.0.0.1:8080',
);
```

Créer `lib/services/ingredient_api.dart`. Première version : injection d'un `http.Client`, méthode `list()`.

```dart
Future<List<Ingredient>> list() async {
  final response = await client
      .get(Uri.parse('$apiBaseUrl/ingredients'), headers: {
        'Accept': 'application/json',
      })
      .timeout(const Duration(seconds: 10));

  if (response.statusCode != 200) {
    throw Exception('HTTP ${response.statusCode}');
  }
  final data = jsonDecode(utf8.decode(response.bodyBytes)) as List;
  return data.map((e) =>
      Ingredient.fromJson(e as Map<String, dynamic>)).toList();
}
```

Imports : `dart:convert`, `package:http/http.dart` (alias http), consts, Ingredient. Montrer `Future`, `async/await`, le timeout et l'échec réseau. Le propriétaire du client le fermera dans dispose.

### 6.5 — Affichage et états

Créer `lib/pages/ingredient_list.dart` avec StatefulWidget et FutureBuilder. Construire le Future dans initState, et le remplacer par un nouvel appel dans setState lors d'un rafraîchissement. Ne jamais relancer systématiquement une requête dans build.

```dart
late Future<List<Ingredient>> _future;

@override
void initState() {
  super.initState();
  _future = widget.api.list();
}

void reload() {
  setState(() {
    _future = widget.api.list();
  });
}
```

Dans FutureBuilder :
- waiting -> CircularProgressIndicator ;
- hasError -> message compréhensible et bouton Réessayer ;
- liste vide -> « No ingredients yet » ;
- liste non vide -> `ListView.builder`. Afficher la rareté et l'unité avec le nom.

### 6.6 — Démonstration

Créer un ingrédient avec curl, cliquer sur Actualiser, constater la nouvelle ligne. Arrêter l'API puis essayer de charger ; constater l'erreur contrôlée, redémarrer et réessayer.

```bash
(cd frontend && flutter analyze)
```

Supprimer ou adapter le test du compteur généré par Flutter.

**Jalon :** `part1-06`. L'application est connectée à PostgreSQL par l'intermédiaire de l'API.

---

## Séance 07 — CRUD depuis Flutter

**Objectif :** effectuer toutes les opérations sur les ingrédients sans curl.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 7.1 | Compléter IngredientApi |
| 20–40 | 7.2 | Page détail et navigation |
| 40–70 | 7.3 | Formulaire et création |
| 70–90 | 7.4 | Édition |
| 90–105 | 7.5 | Suppression |
| 105–120 | 7.6 | Gestion des erreurs, test, tag |

### 7.1 — Compléter le service HTTP

| Dart | HTTP | Retour |
|---|---|---|
| `list()` | GET /ingredients | Future<List<Ingredient>> |
| `getById(id)` | GET /ingredients/{id} | Future<Ingredient> |
| `create(data)` | POST /ingredients | Future<Ingredient> |
| `update(id,data)` | PUT /ingredients/{id} | Future<Ingredient> |
| `delete(id)` | DELETE /ingredients/{id} | Future<void> |

Factoriser les en-têtes et le décodage. Pour POST/PUT, envoyer `jsonEncode(data)` avec Content-Type application/json. Pour DELETE 204, ne pas appeler jsonDecode sur un corps vide. Ne pas considérer tout statut non-200 comme une erreur (201 et 204 sont des succès).

### 7.2 — Page de détail

Fichier `lib/pages/ingredient_details.dart`. Sur un tap, naviguer avec Navigator.push et MaterialPageRoute ; appeler GET /ingredients/{id}. Montrer tous les champs, les boutons Edit et Delete. Expliquer le passage de paramètres et le résultat d'une route.

### 7.3–7.4 — Formulaire commun

Créer `lib/pages/ingredient_form.dart`. Un seul formulaire sert à la création et à la modification, selon la présence d'un Ingredient initial.

- `GlobalKey<FormState>`, TextFormField pour nom et description.
- DropdownButtonFormField pour unit ; valeur contrôlée g/ml/piece.
- DropdownButtonFormField<int> ou Slider avec divisions pour rarity (1 à 5).
- TextEditingController : initialiser à partir du modèle, libérer dans dispose.
- Valider les champs localement, mais rappeler que la validation du backend reste obligatoire.
- Pour la soumission, désactiver le bouton pendant l'appel ; ne pas fermer la page en cas de 400/409/réseau indisponible.

Exemple de structure :

```dart
Future<void> save() async {
  if (!_formKey.currentState!.validate() || _saving) return;
  setState(() => _saving = true);
  try {
    final data = <String, dynamic>{
      'name': _nameController.text.trim(),
      'description': _descriptionController.text,
      'unit': _unit,
      'rarity': _rarity,
    };
    if (widget.ingredient == null) {
      await widget.api.create(data);
    } else {
      await widget.api.update(widget.ingredient!.id, data);
    }
    if (!mounted) return;
    Navigator.pop(context, true);
  } catch (e) {
    if (!mounted) return;
    // Afficher le message utilisateur sans masquer le formulaire.
    showError(context, e);
  } finally {
    if (mounted) setState(() => _saving = false);
  }
}
```

Code à intégrer au State avec les champs et la fonction showError à écrire. Ne jamais appeler setState ni utiliser un context après un await sans contrôler la durée de vie du widget.

Après retour d'un formulaire avec true, la page précédente recharge ses données ; idem après retour de la page détail.

### 7.5 — Suppression

Utiliser `showDialog<bool>` et demander confirmation. En cas d'annulation, aucun appel réseau. Après un 204, revenir à la liste et recharger. Si l'objet a disparu entre-temps (404), afficher le message et permettre un rafraîchissement.

### 7.6 — Vérification

Depuis Flutter : créer « Silver Leaf », éditer sa rareté, consulter le détail, vérifier le changement par curl, tenter de créer un doublon, puis supprimer. Vérifier qu'un champ invalide n'est pas envoyé et qu'une erreur serveur est affichée. Après redémarrage de l'API, les modifications persistent.

**Jalon :** `part1-07`.

---

## Séance 08 — Architecture du frontend

**Objectif :** préparer proprement l'ajout ultérieur de l'authentification, en reprenant les conventions Flutter du template.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 8.1 | Organisation et thème |
| 20–45 | 8.2 | BaseApi partagé |
| 45–65 | 8.3 | Erreurs typées |
| 65–85 | 8.4 | Composition et états UI |
| 85–105 | 8.5 | Tests HTTP et widget |
| 105–120 | 8.6 | Vérification globale, tag |

### 8.1 — Découpage

```text
frontend/lib/
├── main.dart
├── app.dart
├── consts.dart
├── theme.dart
├── models/ingredient.dart
├── pages/
│   ├── ingredient_list.dart
│   ├── ingredient_details.dart
│   └── ingredient_form.dart
├── services/
│   ├── base_api.dart
│   └── ingredient_api.dart
└── widgets/ingredient_tile.dart
```

Le template utilise `pages/` et `services/base_api.dart` : conserver ces noms. main appelle runApp, app construit MaterialApp et les dépendances, theme définit couleurs/typographie, les pages et widgets s'occupent de l'affichage.

### 8.2 — BaseApi

Créer un client partagé plutôt que répéter URI, en-têtes, timeout, vérification de statut et décodage dans chaque service. Préférer un objet BaseApi injecté dans IngredientApi et, plus tard, AuthApi ; éviter que chaque classe construise son propre état de session.

Interfaces attendues (à implémenter par étapes) :

```dart
Future<http.Response> request(String method, String path, {Object? body});
dynamic decode(http.Response response);
```

request assemble une URL absolue correcte sans double slash ni slash final accidentel (le routeur attend exactement /ingredients). Utiliser un unique client injecté, une durée limite et des requêtes reproductibles. Ne pas suivre les redirections automatiquement pour les futurs appels contenant des tokens. Cette méthode envoie et retourne une réponse brute ; decode vérifie les statuts, décode le JSON UTF-8 et retourne null pour un succès sans body.

### 8.3 — Erreurs

Créer ApiException avec statusCode et message utilisateur. Distinguer erreurs HTTP, réseau/timeout et contrat JSON invalide. Si le serveur renvoie du texte au lieu de JSON (proxy, route inexistante), conserver un message de secours. Ne pas afficher ni journaliser les corps bruts des réponses qui peuvent être sensibles.

### 8.4 — Injection de dépendances et états

Créer le client une fois au niveau racine de l'application, transmettre les services nécessaires via les constructeurs. Utiliser setState pour les états locaux ; ne pas introduire Riverpod/BLoC pour ce catalogue simple. Conserver un seul endroit responsable du chargement et du rafraîchissement.

### 8.5 — Tests

Avec `package:http/testing.dart` et `flutter_test` :

- MockClient retourne 200 avec un tableau JSON ; vérifier le modèle décodé.
- MockClient vérifie méthode/URL/headers/body d'un POST, retourne 201.
- DELETE 204 sans corps.
- Réponse 409, message d'erreur ; réponse non JSON, erreur contrôlée.
- Un test de widget pour montrer chargement puis liste vide ou liste peuplée (API fake).

Exemple :

```dart
final client = MockClient((request) async {
  expect(request.method, 'GET');
  expect(request.url.path, '/ingredients');
  return http.Response(
    '[{"id":1,"name":"Moonflower","description":"","unit":"g","rarity":3}]',
    200,
    headers: {'content-type': 'application/json'},
  );
});
// Injecter client dans BaseApi puis IngredientApi, vérifier list().
```

### 8.6 — Validation de fin de bloc

```bash
(cd frontend && dart format lib test && flutter analyze && flutter test)
```

Démontrer le CRUD de bout en bout avec le vrai backend. À ce stade, le frontend est fonctionnel et n'a encore aucun écran de connexion.

**Jalon :** `part1-08`.

---

# Bloc C — Retour au backend : cycle de vie et authentification (6 h)

## Séance 09 — Cycle de vie du serveur

**Objectif :** traiter correctement les signaux, les erreurs de démarrage et l'arrêt ; préparer les futures tâches de nettoyage.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 9.1 | Context et délais d'attente |
| 20–40 | 9.2 | Goroutines |
| 40–60 | 9.3 | Channels et select |
| 60–75 | 9.4 | Signal.NotifyContext |
| 75–100 | 9.5 | Graceful shutdown |
| 100–120 | 9.6 | Tests, tag |

### 9.1 — Context

Montrer la chaîne `r.Context() -> service -> repository`. Pour les opérations bornées (health, démarrage), utiliser WithTimeout et defer cancel. Distinguer le contexte HTTP, le contexte de vie de l'application et le nouveau contexte de shutdown.

### 9.2–9.5 — Server.Run

Dans `cmd/api/main.go` :

```go
ctx, stop := signal.NotifyContext(
    context.Background(), os.Interrupt, syscall.SIGTERM,
)
defer stop()
```

Encapsuler le démarrage dans `run() error`, appelé par main. Les erreurs remontent jusqu'à main ; éviter log.Fatal dans les fonctions internes (os.Exit ne déclenche pas les defer).

Dans `internal/api/server.go`, faire évoluer le serveur :

```go
func (s *Server) Run(ctx context.Context) error {
    errCh := make(chan error, 1)
    go func() { errCh <- s.http.ListenAndServe() }()

    select {
    case err := <-errCh:
        if errors.Is(err, http.ErrServerClosed) {
            return nil
        }
        return err
    case <-ctx.Done():
        shutdownCtx, cancel := context.WithTimeout(
            context.Background(), 10*time.Second)
        defer cancel()
        if err := s.http.Shutdown(shutdownCtx); err != nil {
            _ = s.http.Close() // arrêt forcé après le délai
            <-errCh
            return err
        }
        err := <-errCh
        if !errors.Is(err, http.ErrServerClosed) {
            return err
        }
        return nil
    }
}
```

Attendre la fin du serveur avant de fermer les ressources. Garder les contextes des requêtes indépendants du signal global pendant le drainage : ne pas annuler d'emblée les requêtes à terminer. En cas d'arrêt forcé, les handlers doivent respecter leurs contextes et délais. Présenter channel bufferisé, select et différence entre concurrence et parallélisme.

Dès S11, le main annule aussi le contexte des workers (y compris si Run échoue), attend leur fin avec WaitGroup, puis ferme le pool. Préparer cette structure maintenant ; ne pas lancer de goroutine orpheline.

### 9.6 — Tests

- Ctrl+C pendant une requête lente (handler de test temporaire, retiré ensuite) : elle a le temps de finir dans le budget.
- Un second serveur tente d'utiliser le même port : erreur de démarrage propagée.
- Rejouer les tests et ouvrir Flutter : aucune modification des API.

```bash
(cd backend && go test ./... && go vet ./...)
# Si disponible sur la plateforme :
(cd backend && go test -race ./...)
```

**Jalon :** `part1-09`.

---

## Séance 10 — Comptes utilisateurs et JWT

**Objectif :** protéger le même CRUD, sans introduire encore le renouvellement des tokens.

| Min | Étape | Action |
|---:|---|---|
| 00–15 | 10.1 | Migration et modèle UserAccount |
| 15–30 | 10.2 | Repository |
| 30–50 | 10.3 | Service et bcrypt |
| 50–65 | 10.4 | Exécutable createuser |
| 65–90 | 10.5 | Login et TokenManager |
| 90–110 | 10.6 | RequireAuth et profile |
| 110–120 | 10.7 | Protéger le CRUD, tests, tag |

Préparer la migration, les signatures et une version de secours de la CLI ; le but du live coding est de comprendre le parcours du mot de passe jusqu'au contrôle du JWT.

### 10.1 — Table des comptes

`backend/migrations/0002_user_account.sql` :

```sql
CREATE TABLE user_account (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

Appliquer avec la commande de S04, en changeant le fichier. Ajouter `internal/model/user_account.go`. Le modèle contient ID, Username, PasswordHash, CreatedAt ; PasswordHash porte `json:"-"`. Ne pas exposer directement les données d'authentification via JSON.

### 10.2 — Repository

`db/repositories/user_account.go` : Create, FindByUsername. Requête INSERT paramétrée avec RETURNING des champs nécessaires, SELECT par username. Mapper conflit et not found. Ajouter DB.UserAccounts.

### 10.3 — Service et hashage

```bash
cd backend
go get golang.org/x/crypto/bcrypt@v0.58.0
```

Créer `services/user_account.go` :
- Normaliser username (trim + lowercase), 3 à 64 caractères ASCII choisis pour l'exercice (lettres, chiffres, _, -, .) ; contrainte UNIQUE.
- Mot de passe : 12 à 72 octets pour le cours, borne haute bcrypt ; ne jamais tronquer ni normaliser le mot de passe.
- `bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)` ; stocker uniquement le résultat.
- Au login, `bcrypt.CompareHashAndPassword`. Utiliser un hash factice pré-calculé au démarrage pour un username valide mais inconnu, afin de réduire les différences de temps. Réponse 401 identique pour mauvais compte ou mot de passe.

Bcrypt est conservé par cohérence avec le template. Démontrer différence entre hashage et signature. Le hashage bcrypt est volontairement coûteux.

### 10.4 — CLI

Créer `cmd/createuser/main.go`, avec flag -username, lecture du mot de passe deux fois via `golang.org/x/term.ReadPassword` (terminal interactif uniquement pour ce cours), contexte avec timeout, DB et UserService. Ne pas passer le mot de passe en option shell ni écrire celui-ci dans les logs.

```bash
go get golang.org/x/term@v0.47.0
go run ./cmd/createuser -username alice
```

### 10.5 — JWT et Login

```bash
go get github.com/golang-jwt/jwt/v5@v5.3.1
```

Créer `internal/utils/token_manager.go`, `services/auth_service.go`, `api/handlers/auth.go` :

- AuthService valide le login puis émet un JWT HS256.
- Claims : sub (ID utilisateur encodé en chaîne), username, iss=potionlab, aud=potionlab-api, iat, exp. TTL normal de 15 min. Ne jamais mettre le mot de passe dans le JWT.
- Générer un secret aléatoire sur le poste, par exemple `openssl rand -hex 32`, copier le résultat dans JWT_SECRET du .env local. Valider le format hex et la taille décodée de 32 octets ; refuser le démarrage en l'absence de valeur correcte. Le secret n'est requis qu'à partir de S10, par le processus API (pas par la CLI de création).
- Créer NewTokenManager avec validation TTL/clé. Le JWT est signé et vérifié avec la même clé.

Extrait de la validation des claims :

```go
token, err := jwt.ParseWithClaims(raw, claims,
    func(t *jwt.Token) (any, error) { return secret, nil },
    jwt.WithValidMethods([]string{"HS256"}),
    jwt.WithExpirationRequired(),
    jwt.WithIssuer("potionlab"),
    jwt.WithAudience("potionlab-api"),
)
```

Initialiser claims avec un objet JWTClaims non nil contenant jwt.RegisteredClaims. Vérifier err, token.Valid, présence et validité de sub (entier strictement positif), username et iat (non futur au-delà d'une faible tolérance définie). Toujours contrôler exp avant de lire sa valeur. Différence entre décoder le payload et vérifier sa signature.

Dans Login handler, décoder strictement le DTO de connexion, appeler le service, retourner 200 sans body et `Authorization: Bearer <JWT>`, `Cache-Control: no-store`. Ajouter dès maintenant un rate limiter simple par IP sur login si l'on partage le serveur avec d'autres machines ; sa version complète est S11.

### 10.6 — Middleware

Créer `api/middlewares/middlewares.go` (type Middleware) et `auth.go`. Le middleware reçoit le TokenManager, extrait Authorization (schéma Bearer insensible à la casse), refuse une valeur manquante/mal formée, vérifie le JWT, puis ajoute un objet Claims au contexte avec une clé privée typée. Répondre 401 et WWW-Authenticate: Bearer en cas de token absent/invalide ; ne pas exécuter le handler.

Ajouter `GET /auth/profile`, protégé, qui retourne sub sous forme de chaîne, username, expires_at (date ISO 8601). Utilité : vérifier une session côté Flutter.

### 10.7 — Envelopper toutes les routes métier

```go
mux.HandleFunc("GET /ingredients", requireAuth(ingredientHandler.List))
mux.HandleFunc("GET /ingredients/{id}", requireAuth(ingredientHandler.Get))
mux.HandleFunc("POST /ingredients", requireAuth(ingredientHandler.Create))
mux.HandleFunc("PUT /ingredients/{id}", requireAuth(ingredientHandler.Update))
mux.HandleFunc("DELETE /ingredients/{id}", requireAuth(ingredientHandler.Delete))
```

Les routes health et login restent publiques. À ce jalon, le JWT est valide jusqu'à expiration ; pas de révocation immédiate, pas encore de refresh ni logout.

**Démonstration :** appeler GET /ingredients sans token -> 401. Obtenir un JWT via login (annexe B), appeler la même route avec Authorization -> 200. Tester token modifié et expiré. Montrer que Flutter construit en S08 n'est plus autorisé : c'est volontaire.

**Jalon :** `part1-10`. Ne pas déployer sur un serveur public cette version intermédiaire.

## Séance 11 — Sessions, rotation et protection des accès

**Objectif :** atteindre le niveau du template, tout en maîtrisant les scénarios d'expiration, de révocation et de concurrence.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 11.1 | Migration et refresh token opaque |
| 20–40 | 11.2 | Création de session et liaison JWT |
| 40–65 | 11.3 | Refresh transactionnel |
| 65–80 | 11.4 | Logout et vérification de session |
| 80–100 | 11.5 | Rate limiting et échecs de login |
| 100–120 | 11.6 | Cleanup, tests et tag |

**Préparation enseignant :** préparer les repositories techniques et les tests d'intégration de rotation avant le cours. Coder en direct la transaction, le middleware et le mécanisme de rafraîchissement ; utiliser les fichiers préparés pour le SQL répétitif.

### 11.1 — Migration et modèle de session

`backend/migrations/0003_auth_session.sql` :

```sql
CREATE TABLE refresh_token (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_account_id BIGINT NOT NULL
        REFERENCES user_account(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_refresh_token_user ON refresh_token(user_account_id);

CREATE TABLE login_failure (
    username TEXT PRIMARY KEY,
    attempts INT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    window_started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

Le champ window_started_at rend explicite la fenêtre fixe de comptabilisation, plutôt que de mesurer l'écart depuis la dernière tentative comme dans le template. Appliquer la migration (commande S04).

Créer les repositories `refresh_token.go` et `login_failure.go`. Un refresh token est opaque, généré par CSPRNG, non par JWT :

```go
b := make([]byte, 32)
if _, err := rand.Read(b); err != nil {
    // Propager l'erreur ; ne pas créer de session.
}
raw := base64.RawURLEncoding.EncodeToString(b)
sum := sha256.Sum256([]byte(raw))
hash := hex.EncodeToString(sum[:])
```

Seul hash est stocké ; le client reçoit raw. La SHA-256 est adaptée à ce token aléatoire de forte entropie ; ce n'est pas le mécanisme de stockage des mots de passe. Durées : access 15 min, refresh 7 jours à compter de son émission ; chaque rotation renouvelle la durée pour ce cours (durée totale de session non bornée, à discuter).

### 11.2 — Émission et liaison de session

Étendre AuthService.Login : après validation du compte, créer la session dans refresh_token et émettre un JWT avec le claim `refresh_token_hash` comme dans le template (identifiant de liaison signé, jamais le token brut). Générer et signer avant de valider la transaction, de façon à ne pas consommer une session si la signature échoue. La réponse ne part qu'après commit.

Retourner le couple :
- Authorization: Bearer <JWT>
- X-Refresh-Token: <token opaque>
- Cache-Control: no-store

Les JWT émis en S10 sans liaison de session seront désormais refusés ; refaire un login.

### 11.3 — Rotation

Créer `POST /auth/refresh`. Le token arrive dans X-Refresh-Token ; ne pas envoyer le token en query string. Refuser un token absent, mal formé ou expiré. Implémenter `Rotate` dans le repository sous transaction SQL.

Algorithme (discussion au tableau puis live coding) :

1. Hacher le refresh token reçu et générer un nouveau token/hash.
2. Ouvrir une transaction. Identifier le compte du token ; refuser token inconnu.
3. Verrouiller la ligne du compte avec SELECT ... FOR UPDATE, puis relire et verrouiller la ligne du token par son hash. Ce même ordre compte -> token est utilisé pour les opérations d'émission et révocation, pour sérialiser les actions concurrentes d'un compte.
4. Si token déjà révoqué et encore dans la période de validité initiale : par politique du template, révoquer tous les tokens actifs de ce compte, commit et retourner ErrTokenReused. Expliquer le coût : tous ses appareils sont déconnectés. Si le token est expiré, refuser sans provoquer cette révocation globale.
5. Pour un token actif : mettre revoked_at à now(), insérer le nouveau hash et sa date d'expiration, signer le nouveau JWT associé à ce hash. Si une étape échoue, rollback ; conserver l'ancien token.
6. Commit. Seulement ensuite retourner la nouvelle paire dans les headers.

Requêtes centrales à écrire dans la transaction :

```sql
SELECT id FROM user_account WHERE id=$1 FOR UPDATE;
SELECT id, user_account_id, expires_at, revoked_at
  FROM refresh_token WHERE token_hash=$1 FOR UPDATE;
UPDATE refresh_token SET revoked_at=now() WHERE id=$1;
INSERT INTO refresh_token (user_account_id, token_hash, expires_at)
  VALUES ($1,$2,$3);
-- En cas de replay d'un token révoqué encore valide :
UPDATE refresh_token SET revoked_at=now()
  WHERE user_account_id=$1 AND revoked_at IS NULL;
```

Préciser que le template possède déjà SELECT FOR UPDATE, transaction et détection de reuse. La correction consiste à préserver cette logique, à rendre cohérent le verrouillage des opérations du même compte, à fournir un contexte borné pour le rollback même après annulation d'une requête et à éviter la perte de session sur erreur de signature. Ne pas traiter une erreur de commit comme un succès. Si la réponse réseau se perd après commit, le client doit se reconnecter plutôt que rejouer indéfiniment le refresh précédent.

### 11.4 — Logout et vérification active

Créer `POST /auth/logout` : révoquer par hash du refresh reçu et retourner 204 (idempotent pour un token syntaxiquement valide déjà révoqué ou inconnu). Un token absent/mal formé échoue avec 401. Appliquer la même discipline de verrouillage que pour la rotation.

Compléter RequireAuth par une vérification d'activité via DB, avec le sub converti en int64. Exemple :

```sql
SELECT EXISTS (
  SELECT 1 FROM refresh_token
  WHERE token_hash=$1 AND user_account_id=$2
    AND revoked_at IS NULL AND expires_at > now()
);
```

Si faux -> 401 ; si DB inaccessible -> erreur interne (pas une erreur de credentials). Un ancien access token expire donc immédiatement pour les requêtes suivantes après rotation/logout, même si sa date JWT n'est pas atteinte. Une requête déjà autorisée n'est pas annulée rétroactivement. C'est un compromis assumé du template : les accès ne sont pas totalement stateless.

### 11.5 — Échecs et limitation

Ajouter les paramètres à config (durées validées et valeurs de cours) :

| Paramètre | Valeur |
|---|---|
| AccessTTL | 15 min |
| RefreshTTL | 7 jours |
| MaxFailedAttempts | 5 |
| FailureWindow | 15 min |
| LockoutDuration | 15 min |
| Login rate limiter | burst 5, 1 token / 6 s par IP |
| Refresh + logout limiter | burst 10, 1 token / 2 s par IP |

```bash
cd backend
go get golang.org/x/time/rate@v0.16.0
```

- Normaliser username avant comptage. Le même contrôle s'applique aux noms existants et inexistants pour éviter de révéler les comptes.
- Effectuer l'incrément, le reset de fenêtre et l'activation du verrouillage dans une transaction cohérente ou un UPSERT conditionnel atomique ; la séquence de deux statements non transactionnels du template présente une concurrence possible. Protéger la décision finale d'émettre une session par une nouvelle vérification du verrou. Ne pas avaler les erreurs SQL de comptage ; échouer de manière contrôlée.
- Une tentative réussie efface le compteur si le compte n'est pas verrouillé. Un verrou expire après 15 minutes. Renvoyer 429 et Retry-After (secondes restantes arrondies au supérieur ; message générique).
- RateLimit : map IP -> {limiter, lastSeen}, mutex pour accès partagé, `rate.NewLimiter(rate.Every(interval), burst)`, Allow(), 429 sinon. Utiliser RemoteAddr avec SplitHostPort. Ne pas faire confiance à X-Forwarded-For sans proxy de confiance configuré.
- Le rate limiter est en mémoire, donc par instance. Le verrouillage par compte peut être abusé pour bloquer un utilisateur ; discuter ce compromis de démonstration, à réévaluer en production.

### 11.6 — Tâches périodiques et tests

Ajouter db/cleanup.go. Utiliser time.NewTicker, defer ticker.Stop, select ctx.Done ou ticker.C. Nettoyer :
- refresh tokens expirés depuis une période de rétention (par ex. un jour) ; conserver les tokens révoqués jusqu'à expiration + rétention pour détecter les replays encore valides ;
- login_failure obsolètes et non verrouillés (le nettoyage de cette table est commenté dans le template) ;
- entrées IP inactives du rate limiter (toutes les 5 minutes, ancienneté > 10 min, taille bornée ou politique d'éviction pour une exposition plus large).

Extrait d'assemblage :

```go
workerCtx, cancelWorkers := context.WithCancel(ctx)
var wg sync.WaitGroup
// Avant de démarrer le serveur :
wg.Add(1)
go func() {
    defer wg.Done()
    database.RunCleanup(workerCtx, time.Hour)
}()
// Le rate limiter utilise aussi workerCtx et enregistre son worker.
// Après srv.Run(ctx), même en cas d'erreur :
cancelWorkers()
wg.Wait()
// Fermer le pool seulement après l'arrêt des workers.
```

Utiliser le defer adapté dans run pour garantir le nettoyage si l'assemblage échoue ; ne pas enregistrer un worker après le début de Wait. Limiter les durées des opérations de nettoyage. Assembler services, TokenManager, Health et Auth dans ServerContext (comme le template).

**Tests d'intégration :** login correct et incorrect, JWT expiré/altéré/sans exp, refresh valide puis ancien access refusé, deux refresh simultanés (une rotation au plus ; replay déclenche la révocation convenue), logout + accès refusé, 429/Retry-After, panne DB, arrêt des workers. Pour la démo, réduire temporairement les TTL sur une instance de test, pas dans les valeurs par défaut. Voir annexe B.

**Jalon :** `part1-11`. Le backend est complet, le frontend est toujours volontairement non authentifié.

---

# Bloc D — Flutter et authentification (4 h)

## Séance 12 — Login et accès protégé

**Objectif :** rétablir le CRUD Flutter devenu inaccessible après la protection du backend.

| Min | Étape | Action |
|---:|---|---|
| 00–15 | 12.1 | Observer le 401 |
| 15–35 | 12.2 | AuthApi et paire de tokens |
| 35–60 | 12.3 | Page Login |
| 60–80 | 12.4 | Session et routage des écrans |
| 80–105 | 12.5 | Ajouter Authorization, profil/logout |
| 105–120 | 12.6 | Tests, tag |

### 12.1–12.2 — AuthApi

Constater que la liste renvoie 401 depuis S10. Créer `lib/services/auth_api.dart`. Réutiliser le BaseApi partagé, mais permettre l'appel public de login sans token.

```dart
Future<TokenPair> login(String username, String password) async {
  final response = await base.request(
    'POST', '/auth/login',
    body: {'username': username, 'password': password},
    authenticated: false,
  );
  base.decode(response); // Vérifie le statut, corps vide accepté.
  final auth = response.headers['authorization'];
  final refresh = response.headers['x-refresh-token'];
  if (auth == null || !auth.startsWith('Bearer ') ||
      auth.length <= 7 || refresh == null || refresh.isEmpty) {
    throw const FormatException('Incomplete authentication response');
  }
  return TokenPair(auth.substring(7), refresh);
}
```

Ajouter `TokenPair` (deux chaînes non nulles) et le paramètre authenticated à request. Le backend final S11 expose les deux headers ; en Web, Access-Control-Expose-Headers doit les rendre lisibles (annexe C).

### 12.3 — Écran de login

Créer `lib/pages/login.dart`. Formulaire username + password (obscureText), bouton Sign in, indicateur de progression, validation des champs requis et désactivation du bouton pendant l'envoi. 401 au login signifie identifiants invalides, pas une session à rafraîchir. 429 : afficher un message demandant d'attendre, utiliser Retry-After lorsqu'il est disponible. Effacer le champ mot de passe à la fermeture de l'écran ; dispose des contrôleurs. Pas de mémorisation du mot de passe.

### 12.4 — Session

Créer `lib/pages/session.dart` et un contrôleur de session partagé (p. ex. ChangeNotifier, dans `services/session_controller.dart`). Une seule source de vérité pour TokenPair et les états :
- anonymous : login ;
- authenticating : login en cours ;
- authenticated : dashboard et ingrédients ;
- restoring : introduit en S13 pour le démarrage.

L'état de session pilote l'écran racine ; ne pas empiler indéfiniment login et dashboard avec Navigator.push.

À ce stade, stocker seulement la paire en mémoire. Un redémarrage de l'application nécessite un nouveau login.

### 12.5 — Autorisation, profil et logout

BaseApi ajoute uniquement pour les requêtes authentifiées :

```dart
headers['Authorization'] = 'Bearer ${session.accessToken}';
```

Pas de transmission du token vers une URL tierce ; base URL fixe et redirections désactivées. Toute requête métier utilise ce client partagé.

Créer dashboard.dart : accès à la liste, profil via GET /auth/profile et bouton Logout. Appel POST /auth/logout avec X-Refresh-Token puis vider la session locale, y compris si la réponse réseau échoue (dans ce cas avertir que la révocation serveur n'a pas été confirmée). Sur 401 d'une route protégée, revenir au login à ce jalon ; en S13, essayer d'abord le refresh.

### 12.6 — Vérifier

Login incorrect, login correct, affichage catalogue, édition d'un ingrédient, profil, logout, retour à l'écran de connexion. Avec curl, vérifier que l'access token de la session déconnectée n'est plus accepté.

**Jalon :** `part1-12`.

---

## Séance 13 — Gestion complète des sessions Flutter

**Objectif :** reconnecter l'utilisateur automatiquement avec rotation des tokens, restaurer une session et gérer proprement les échecs.

| Min | Étape | Action |
|---:|---|---|
| 00–20 | 13.1 | TokenStorage sécurisé |
| 20–40 | 13.2 | Refresh et nouvelle paire |
| 40–65 | 13.3 | Retry unique et single-flight |
| 65–85 | 13.4 | Restauration au lancement |
| 85–105 | 13.5 | Expiration, erreurs et logout concurrent |
| 105–120 | 13.6 | Tests bout en bout, tag |

### 13.1 — Stockage local

```bash
cd frontend
flutter pub add flutter_secure_storage
```

Créer `lib/token_storage.dart` : abstraction read/write/delete autour de FlutterSecureStorage (même principe que le template). Sur desktop/mobile, vérifier le coffre de la plateforme avant le cours (notamment les dépendances Linux). En cas de coffre indisponible, signaler le problème ; ne pas basculer silencieusement vers un fichier ou SharedPreferences.

Pour réduire le risque d'une paire incomplète après une interruption, sérialiser les deux tokens dans une seule entrée logique, et invalider toute valeur mal formée. Ne jamais afficher la paire ou la copier dans les logs.

Variante Flutter Web : rester en mémoire pour l'exercice ; une stratégie de persistance navigateur nécessite un choix de sécurité spécifique (stockage accessible au JavaScript, XSS, cookies/CSRF suivant la stratégie). Ne pas prétendre que le stockage navigateur équivaut au coffre natif. Aucun token persistant dans localStorage pour cette variante.

### 13.2 — Refresh

AuthApi appelle POST /auth/refresh sans access token, avec X-Refresh-Token courant. Lire la nouvelle paire exactement comme au login. Remplacer la paire ensemble en mémoire et dans le stockage natif. Un 401 de refresh indique que la session n'est plus valide ; effacer la paire et revenir à login. Un problème de transport peut avoir consommé le token côté serveur, donc pas de retry aveugle du même refresh ; indiquer la nécessité d'une reconnexion si l'état est incertain. Un 429 ne doit pas provoquer une boucle de requêtes.

### 13.3 — Refresh single-flight et retry

Le template protège le refresh par `_refreshing` sur chaque instance de BaseApi ; dans une application avec plusieurs services, une future par instance ne suffit pas. Le placer dans le SessionController partagé, avec un seul client et un seul état de paire.

Principe :

```dart
Future<void>? _refreshing;

Future<void> refreshOnce() {
  return _refreshing ??= _performRefresh()
      .whenComplete(() => _refreshing = null);
}
```

Former une requête authentifiée :
1. Capturer la génération de session et l'access token effectivement envoyé.
2. Envoyer la requête.
3. Si réponse non-401, traiter normalement.
4. Si 401, vérifier que la session appartient toujours au même login (pas de logout ni de reconnexion entre-temps). Si le token a déjà été renouvelé depuis l'envoi, ne pas refaire un refresh ; sinon attendre refreshOnce (les autres appels attendent la même Future).
5. Si renouvellement réussi dans la même génération de session, reconstruire la requête avec les nouveaux headers et la renvoyer **une seule fois**. Sinon terminer la session ou afficher l'erreur appropriée.
6. Si deuxième réponse 401, expirer la session ; jamais de boucle.

Le retry métier n'est effectué qu'après un 401 émis par le middleware avant exécution du handler. Ne pas répéter automatiquement un POST/PUT/DELETE après un timeout ou une erreur réseau : résultat potentiellement inconnu.

### 13.4 — Restaurer une session

Au lancement, état restoring :
- Lire la paire locale (natifs) ; si absente/incomplète, afficher login.
- Appeler GET /auth/profile avec l'access token restauré.
- Si 401, effectuer un refresh unique puis retenter le profil.
- Si la session est validée, afficher le dashboard.
- Si les identifiants de session sont rejetés, vider stockage et afficher login.
- Si backend indisponible avant tout refresh, afficher erreur/réessayer sans assimiler systématiquement une erreur de réseau à un mot de passe invalide.

### 13.5 — Concurrence et logout

Introduire un numéro de génération de session (incrément au login ou logout) distinct du renouvellement du token. Une réponse de refresh d'une ancienne génération ne peut ni réécrire les tokens d'une nouvelle session ni rouvrir le dashboard.

Sérialiser les écritures/suppressions de TokenStorage et les transitions de login/logout. Pour logout pendant un refresh : empêcher les nouveaux appels, attendre le refresh en cours avec un délai borné, révoquer le dernier refresh token connu, puis effacer la paire à coup sûr. Si injoignable ou résultat incertain, fermer localement la session et indiquer que la révocation serveur n'est pas confirmée.

### 13.6 — Tests et démonstration finale

- Access token expiré : la liste se recharge après un seul renouvellement.
- Plusieurs appels simultanés après expiration : une seule requête refresh ; les autres utilisent la paire renouvelée.
- Ancien refresh token rejoué : le serveur révoque les sessions selon la politique du cours, l'application revient au login.
- Redémarrage app native : restauration ; Web en mémoire : reconnexion attendue.
- Session expirée/invalidée : retour au login sans boucle.
- Logout pendant renouvellement : aucun retour intempestif au dashboard.
- Réseau indisponible : message, pas de requête infinie.
- Vérifier les réponses 204, 400, 409 et 429.

Utiliser MockClient avec réponses séquentielles et un faux TokenStorage ; accélérer la démonstration d'expiration sur un profil de test (par ex. accessTTL 10 s). Réinitialiser aux valeurs normales ensuite.

```bash
(cd backend && go fmt ./... && go mod tidy && go vet ./... && go test ./...)
(cd frontend && dart format lib test && flutter analyze && flutter test)
```

**Jalon :** `part1-13`. Une application Potion Lab authentifiée, avec CRUD persistant, prête pour l'introduction des relations entre entités.

---

# Annexes pratiques

## A. Arborescence finale

Organisation volontairement alignée sur le template MyRentTool ; seuls les composants nécessaires à Potion Lab sont ajoutés.

```text
potionlab/
├── backend/
│   ├── cmd/
│   │   ├── api/main.go
│   │   └── createuser/main.go
│   ├── internal/
│   │   ├── api/
│   │   │   ├── server.go
│   │   │   ├── routes.go
│   │   │   ├── handlers/
│   │   │   │   ├── health.go
│   │   │   │   ├── ingredient.go
│   │   │   │   └── auth.go
│   │   │   └── middlewares/
│   │   │       ├── middlewares.go
│   │   │       ├── logging.go
│   │   │       ├── auth.go
│   │   │       ├── rate_limit.go
│   │   │       └── cors.go (si Web)
│   │   ├── config/config.go
│   │   ├── db/
│   │   │   ├── db.go
│   │   │   ├── cleanup.go
│   │   │   └── repositories/
│   │   │       ├── ingredient.go
│   │   │       ├── user_account.go
│   │   │       ├── refresh_token.go
│   │   │       └── login_failure.go
│   │   ├── model/
│   │   │   ├── ingredient.go
│   │   │   ├── errors.go
│   │   │   └── user_account.go
│   │   ├── services/
│   │   │   ├── health.go
│   │   │   ├── ingredient.go
│   │   │   ├── user_account.go
│   │   │   ├── auth_service.go
│   │   │   └── errors.go
│   │   └── utils/
│   │       ├── utils.go
│   │       └── token_manager.go
│   ├── migrations/
│   │   ├── 0001_ingredient.sql
│   │   ├── 0002_user_account.sql
│   │   └── 0003_auth_session.sql
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── lib/
│   │   ├── main.dart
│   │   ├── app.dart
│   │   ├── consts.dart
│   │   ├── theme.dart
│   │   ├── token_storage.dart
│   │   ├── models/ingredient.dart
│   │   ├── models/token_pair.dart
│   │   ├── pages/
│   │   │   ├── login.dart
│   │   │   ├── dashboard.dart
│   │   │   ├── session.dart
│   │   │   ├── ingredient_list.dart
│   │   │   ├── ingredient_details.dart
│   │   │   └── ingredient_form.dart
│   │   ├── services/
│   │   │   ├── base_api.dart
│   │   │   ├── auth_api.dart
│   │   │   ├── ingredient_api.dart
│   │   │   └── session_controller.dart
│   │   └── widgets/ingredient_tile.dart
│   ├── test/
│   ├── pubspec.yaml
│   └── pubspec.lock
├── docker/compose.yaml
├── .env.example
├── .gitignore
└── README.md
```

Les répertoires de plateforme générés par Flutter et les fichiers Go *_test.go ne sont pas détaillés dans cet arbre. L'outil Air (.air.toml du template) peut être ajouté facultativement après S03 ; inutile pour comprendre l'API.

## B. Commandes de démonstration et recette de validation

Toutes les commandes supposent un backend local. Préparer un terminal par rôle : Docker, API, curl, Flutter. Exemples Bash ; les secrets de démo ne doivent pas apparaître dans les captures ou journaux partagés.

### B.1 — Démarrage

Depuis la racine :

```bash
# En S04 et après ; ne pas relancer les migrations déjà appliquées.
docker compose --env-file .env -f docker/compose.yaml up -d --wait
(cd backend && go run ./cmd/api)
```

```bash
BASE=http://127.0.0.1:8080
curl -i "$BASE/health/up"
# Disponible à partir de S04 :
curl -i "$BASE/health/db"
```

### B.2 — CRUD reproductible (S02 à S09)

Utiliser un nom de démonstration unique. jq est recommandé ici pour capturer l'ID. En S10+, ajouter systématiquement le header Authorization aux requêtes métier ; annexe B.3.

```bash
NAME="Moonflower-$(date +%s)"
curl -i "$BASE/ingredients"
CREATED=$(curl -fsS -X POST "$BASE/ingredients" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$NAME\",\"description\":\"Midnight petals\",\"unit\":\"g\",\"rarity\":3}")
printf '%s\n' "$CREATED"
ID=$(printf '%s' "$CREATED" | jq -r '.id')

curl -i "$BASE/ingredients/$ID"
curl -i -X PUT "$BASE/ingredients/$ID" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$NAME\",\"description\":\"Updated petals\",\"unit\":\"g\",\"rarity\":4}"
# Doublon : 409
curl -i -X POST "$BASE/ingredients" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$NAME\",\"unit\":\"g\",\"rarity\":4}"
# Rareté invalide : 400
curl -i -X POST "$BASE/ingredients" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Test","unit":"g","rarity":6}'
curl -i -X DELETE "$BASE/ingredients/$ID" # 204
curl -i "$BASE/ingredients/$ID" # 404
```

Pour peupler la liste Flutter, depuis un catalogue vide (avant S10) :

```bash
for payload in \
  '{"name":"Dragon Scale","description":"Scale from a fire dragon","unit":"piece","rarity":5}' \
  '{"name":"Moonflower","description":"Petals harvested at midnight","unit":"g","rarity":3}' \
  '{"name":"Phoenix Feather","description":"Feather from a mythical bird","unit":"piece","rarity":5}' \
  '{"name":"Mandrake Root","description":"Root from the enchanted forest","unit":"g","rarity":2}' \
  '{"name":"Troll Blood","description":"Vial from a cave troll","unit":"ml","rarity":4}' \
  '{"name":"Crystal Dust","description":"Powdered magic crystal","unit":"g","rarity":1}'
do
  curl -fsS -X POST "$BASE/ingredients" \
    -H 'Content-Type: application/json' -d "$payload" || break
  printf '\n'
done
```

Ne pas rejouer ce peuplement sur un catalogue déjà rempli (le serveur répondrait 409 au premier doublon). Tester aussi PUT sur ID inexistant, ID non numérique, doublon durant PUT et réponse vide de GET sur un catalogue initialement vide.

### B.3 — Authentification (S10+)

Créer le compte de démonstration avec la CLI, puis utiliser une lecture interactive du mot de passe dans le terminal. Cette commande transmet le mot de passe à jq par l’entrée standard, sans le placer dans les arguments de curl ou de jq :

```bash
# Terminal API déjà démarré ; compte alice créé.
read -rs -p "Password: " PW; printf '\n'
HEADERS=$(mktemp)
# Le fichier temporaire contient des tokens : recommandé de travailler hors partage écran.
printf '%s' "$PW" | jq -Rs --arg user alice '{username:$user,password:.}' | \
  curl -fsS -D "$HEADERS" -o /dev/null -X POST "$BASE/auth/login" \
    -H 'Content-Type: application/json' --data-binary @-
unset PW
ACCESS=$(awk 'tolower($1)=="authorization:" {gsub(/\r/,"",$3); print $3}' "$HEADERS")
REFRESH=$(awk 'tolower($1)=="x-refresh-token:" {gsub(/\r/,"",$2); print $2}' "$HEADERS")
rm -f "$HEADERS"
# S10 ne fournit pas encore REFRESH.
curl -i "$BASE/ingredients" # 401
curl -i "$BASE/ingredients" -H "Authorization: Bearer $ACCESS"
curl -i "$BASE/auth/profile" -H "Authorization: Bearer $ACCESS"
```

Pour un atelier où les autres utilisateurs du système local ne sont pas de confiance, préférer un client de test qui conserve ses secrets en mémoire privée : les arguments de processus, même construits depuis des variables shell, peuvent être visibles localement. Les commandes ci-dessus visent une démo sur le poste de cours.

S11 : tester la rotation en sauvegardant l'ancien access puis en relisant les nouveaux headers (même extraction que ci-dessus) :

```bash
OLD_ACCESS="$ACCESS"
OLD_REFRESH="$REFRESH"
HEADERS=$(mktemp)
curl -fsS -D "$HEADERS" -o /dev/null -X POST "$BASE/auth/refresh" \
  -H "X-Refresh-Token: $REFRESH"
ACCESS=$(awk 'tolower($1)=="authorization:" {gsub(/\r/,"",$3); print $3}' "$HEADERS")
REFRESH=$(awk 'tolower($1)=="x-refresh-token:" {gsub(/\r/,"",$2); print $2}' "$HEADERS")
rm -f "$HEADERS"

curl -i "$BASE/ingredients" -H "Authorization: Bearer $OLD_ACCESS" # 401
curl -i "$BASE/ingredients" -H "Authorization: Bearer $ACCESS" # 200
curl -i -X POST "$BASE/auth/logout" -H "X-Refresh-Token: $REFRESH" # 204
curl -i "$BASE/ingredients" -H "Authorization: Bearer $ACCESS" # 401
unset ACCESS REFRESH OLD_ACCESS OLD_REFRESH
```

Ne pas effectuer un test de reuse sur une session dont on a encore besoin : cela révoque tous les tokens actifs du compte. Prévoir un second scénario (nouveau login, refresh, réutilisation de l'ancien refresh, vérification que la nouvelle session est rejetée), puis reconnecter l'utilisateur. En cas de retries rapides, tenir compte des limites 429.

## C. Variante Flutter Web et réseau

Par défaut, le backend écoute uniquement sur 127.0.0.1 et PostgreSQL est publié sur 127.0.0.1. Si Flutter Desktop s'exécute sur cette même machine, aucun CORS n'est nécessaire.

Pour Flutter Web, configurer dans .env l'origine exacte affichée dans le navigateur, par exemple `CORS_ORIGIN=http://localhost:8081`. Le middleware CORS en S05 autorise uniquement cette origine, et est placé avant le mux (et donc avant RequireAuth).

En-têtes à renvoyer pour une origine autorisée :

```text
Access-Control-Allow-Origin: http://localhost:8081
Vary: Origin
Access-Control-Allow-Methods: GET, POST, PUT, DELETE, OPTIONS
Access-Control-Allow-Headers: Accept, Content-Type, Authorization, X-Refresh-Token
Access-Control-Expose-Headers: Authorization, X-Refresh-Token, Retry-After, Location
```

Traiter un preflight OPTIONS autorisé avec 204 avant l'auth ; refuser les origines non autorisées pour cette politique locale. Émettre les headers nécessaires également sur les réponses d'erreur. Pas de credentials cookies dans ce projet. Une requête sans Origin (curl, desktop) continue normalement. CORS est un mécanisme du navigateur, pas un système d'authentification.

Pour tester :

```bash
curl -i -X OPTIONS "$BASE/ingredients" \
  -H 'Origin: http://localhost:8081' \
  -H 'Access-Control-Request-Method: POST' \
  -H 'Access-Control-Request-Headers: content-type,authorization'
(cd frontend && flutter run -d chrome --web-port=8081 \
  --dart-define=API_BASE_URL=http://127.0.0.1:8080)
```

Android émulateur standard : adresse d'hôte souvent 10.0.2.2, à confirmer selon l'environnement ; appareil physique : adresse LAN du poste si serveur et pare-feu le permettent. Android/iOS peuvent bloquer le HTTP non chiffré selon la configuration. Limiter une éventuelle exception au développement ou utiliser HTTPS ; ne pas désactiver globalement les contrôles de transport dans l'application de production.

## D. Corrections et décisions par rapport à go template

Analyse du code fourni, pas un audit de sécurité exhaustif. Les actions ci-dessous sont intégrées au fil rouge et doivent être implémentées/testées pendant la préparation des jalons.

| Point du template | Évolution proposée | Séance |
|---|---|---:|
| JSONDecode et DecodeBody redondants | Une seule fonction, corps borné, JSON strict | 03 |
| Erreur de l'encodeur ignorée | Pré-encoder les petites réponses ; gérer l'erreur d'écriture sans double statut | 03 |
| Serveur sans timeouts explicites | ReadHeader, Read, Write, Idle, borne headers | 03 |
| Load ignore l'erreur dotenv | Ignorer seulement absence ; valider config progressive | 03–10 |
| DSN formaté avec Sprintf | Construction URL sûre, mot de passe non journalisé | 04 |
| Health DB expose pool/latence, faute unavaible | Statut minimal et timeout, journaux de diagnostic internes | 04 |
| Erreurs SQL parfois à mapper | Sentinelles, erreurs métier typées, pas de fuite SQL | 05 |
| Client template construit des URI avec un slash final forcé | URI exactes, centralisées | 08 |
| Shutdown sans attente explicite du serveur/cleanup | Contrôle d'erreur, fermeture après drainage et attente workers | 09–11 |
| Secret JWT trop court seulement signalé | Échec démarrage, 32 octets aléatoires encodés | 10 |
| HS256 vérifié mais exp non obligatoire | Exiger exp, issuer, audience, vérifier sub et iat | 10 |
| Rotation déjà transactionnelle et FOR UPDATE | Conserver ; verrou compte cohérent, signature avant commit, tests de concurrence | 11 |
| Refresh révoqué purgé après un jour, même non expiré | Garder jusqu'à expiration + rétention | 11 |
| Record des échecs en deux statements | Mise à jour atomique et fenêtre explicite | 11 |
| Purge login_failure commentée | Nettoyage périodique réactivé et contrôlé | 11 |
| Rate limit en mémoire, par instance | Assumer monoposte, expliciter limite/proxy/éviction | 11 |
| Refresh Flutter single-flight par instance de BaseApi | État partagé entre tous les services | 13 |
| Écriture séparée des deux tokens | Stockage d'une paire logique, transitions sérialisées | 13 |

Les choix de conception non imposés par le template sont explicitement : module backend, une seule entité, unité et rareté, unicité sensible à la casse, catalogue partagé, DTO strict, client desktop principal, port d'écoute local, token JWT avec issuer/audience et politique de conservation, durée minimale du mot de passe de démonstration, politique de révocation globale en cas de reuse (repris du template). Le protocole d'authentification par headers est conservé tel que dans le projet fourni.

Ce support ne certifie pas le backend pour la production. HTTPS, secrets, déploiement, limites de stockage, journalisation, gestion de compte, politique de session, tests d'intégration, stratégie de sécurité Web et revue des risques sont à approfondir avant une mise en ligne.

## E. Checklist de fin de partie

- [ ] Le dépôt contient backend, frontend et docker ; le fichier racine .env.example documente les paramètres.
- [ ] go.mod est dans backend et pubspec.yaml dans frontend.
- [ ] Les 13 tags permettent de reprendre le live coding.
- [ ] Migration Ingredient appliquée, les seules autres tables sont techniques.
- [ ] POST -> 201/Location, GET -> 200, PUT -> 200, DELETE -> 204.
- [ ] JSON vide, invalide, trop grand et doublons correctement traités.
- [ ] Données conservées après redémarrage.
- [ ] Liste, détail, formulaire et suppression accessibles depuis Flutter.
- [ ] Les 5 routes métier sont protégées par JWT.
- [ ] Création d'utilisateur par CLI ; aucun mot de passe ou refresh brut en DB.
- [ ] Refresh atomique, ancien JWT refusé, rejeu traité, logout révoque.
- [ ] Client : refresh partagé, retry unique, session restaurée sur natif, erreur réseau contrôlée.
- [ ] Rate limiting, expiration et verrouillage testés.
- [ ] Shutdown et arrêt des workers avant fermeture DB.
- [ ] Tests Go et Flutter exécutés ; pas de secret dans Git.

## F. Partie 2 — Point de départ

Les ingrédients sont déjà utilisables. Il restera à ajouter les grimoires et les recettes de potion.

```text
user_account 1 ---- N grimoire
grimoire     1 ---- N potion
potion       1 ---- N potion_ingredient N ---- 1 ingredient
```

Les tables grimoire et potion permettront de travailler les relations OneToMany et les droits par propriétaire. potion_ingredient contiendra potion_id, ingredient_id et quantity : une relation ManyToMany enrichie. SQL : clés étrangères, jointures, transactions, suppression et contraintes. Flutter : écrans liés, sélection d'ingrédients, édition de recettes.

Pas de modification rétroactive des fondamentaux du CRUD des ingrédients ni de l'architecture du projet.

---

**État du support :** déroulé, contrats, commandes et extraits élaborés à partir du template fourni ; les versions intermédiaires du code n'ont pas été générées ni compilées et les tests Go/Flutter/PostgreSQL restent à exécuter lors de leur préparation. Le minutage est indicatif, avec des jalons vérifiables en fin de séance.
