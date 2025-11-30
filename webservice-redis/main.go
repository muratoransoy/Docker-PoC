package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-redis/redis/v8"
	_ "github.com/lib/pq"
)

// DataModel Postgre ve Redis için ortak veri modeli.
type DataModel struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

var ctx = context.Background()
var rdb *redis.Client
var db *sql.DB // Postgre Read-Through için

func init() {
	// Environment değişkenlerini al
	redisAddr := os.Getenv("REDIS_ADDR")
	postgreConnStr := os.Getenv("POSTGRES_CONN")

	if redisAddr == "" || postgreConnStr == "" {
		log.Fatal("REDIS_ADDR veya POSTGRES_CONN environment değişkenleri ayarlanmamış.")
	}

	// Redis Bağlantısı
	rdb = redis.NewClient(&redis.Options{
		Addr: redisAddr, // Compose içi DNS: redis:6379
	})

	// Redis bağlantı testi
	_, err := rdb.Ping(ctx).Result()
	if err != nil {
		log.Fatalf("Redis'e bağlanılamadı: %v", err)
	}
	log.Println("Redis bağlantısı başarılı.")

	// Postgre Bağlantısı (Read-Through için)
	var postgreErr error
	for i := 0; i < 10; i++ {
		db, postgreErr = sql.Open("postgres", postgreConnStr)
		if postgreErr == nil {
			postgreErr = db.Ping()
			if postgreErr == nil {
				log.Println("PostgreSQL (Read-Through) bağlantısı başarılı.")
				return
			}
		}
		log.Printf("PostgreSQL'e bağlanılamıyor (Read-Through), tekrar deneniyor... (%d/10) Hata: %v", i+1, postgreErr)
		time.Sleep(2 * time.Second)
	}
	log.Fatal("PostgreSQL (Read-Through) bağlantısı kurulamadı.")
}

// Redis'e yazma (WebService-Postgre tarafından çağrılır)
func handleSet(w http.ResponseWriter, r *http.Request) {
	var data DataModel
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		http.Error(w, "Geçersiz JSON", http.StatusBadRequest)
		return
	}

	// Redis'e yaz
	err := rdb.Set(ctx, data.Key, data.Value, 0).Err()
	if err != nil {
		log.Printf("Redis yazma hatası: %v", err)
		http.Error(w, "Redis'e yazarken hata oluştu", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Veri Redis'e başarıyla kaydedildi. Key: %s", data.Key)
}

// Redis'ten okuma (Read-Through Cache Pattern)
func handleGet(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		http.Error(w, "Key parametresi gerekli", http.StatusBadRequest)
		return
	}

	// 1. Redis'ten oku (Cache Hit denemesi)
	val, err := rdb.Get(ctx, key).Result()
	if err == redis.Nil {
		// Cache Miss: Redis'te yoksa Postgre'den oku
		log.Printf("Cache Miss: Key=%s, Postgre'den okunuyor.", key)
		var value string
		querySQL := `SELECT value FROM data WHERE key = $1`
		postgreErr := db.QueryRow(querySQL, key).Scan(&value)

		if postgreErr == sql.ErrNoRows {
			http.Error(w, "Veri ne Redis'te ne de Postgre'de bulunamadı", http.StatusNotFound)
			return
		}
		if postgreErr != nil {
			log.Printf("Postgre okuma hatası: %v", postgreErr)
			http.Error(w, "Postgre'den okurken hata oluştu", http.StatusInternalServerError)
			return
		}

		// Read-Through Cache: Postgre'den alındı, tekrar Redis'e yaz
		rdb.Set(ctx, key, value, 0).Err()
		log.Printf("Read-Through: Key=%s, Postgre'den alınıp Redis'e yazıldı.", key)
		val = value

	} else if err != nil {
		log.Printf("Redis okuma hatası: %v", err)
		http.Error(w, "Redis'ten okurken hata oluştu", http.StatusInternalServerError)
		return
	} else {
		log.Printf("Cache Hit: Key=%s, Redis'ten okundu.", key)
	}

	response := DataModel{Key: key, Value: val}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func main() {
	http.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			handleSet(w, r)
		} else {
			http.Error(w, "Sadece POST veya PUT destekleniyor", http.StatusMethodNotAllowed)
		}
	})
	http.HandleFunc("/get", handleGet)
	log.Println("WebService-Redis çalışıyor: 8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
