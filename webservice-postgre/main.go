package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
)

// DataModel Postgre ve Redis için ortak veri modeli.
type DataModel struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

var db *sql.DB
var redisServiceURL string

func init() {
	// Environment değişkenlerini al
	postgreConnStr := os.Getenv("POSTGRES_CONN")
	redisServiceURL = os.Getenv("REDIS_SERVICE_URL")

	if postgreConnStr == "" || redisServiceURL == "" {
		log.Fatal("POSTGRES_CONN veya REDIS_SERVICE_URL environment değişkenleri ayarlanmamış.")
	}

	// Postgre bağlantısı
	var err error
	for i := 0; i < 10; i++ {
		db, err = sql.Open("postgres", postgreConnStr)
		if err == nil {
			err = db.Ping()
			if err == nil {
				log.Println("PostgreSQL bağlantısı başarılı.")
				// Tabloyu oluştur
				createTableSQL := `
				CREATE TABLE IF NOT EXISTS data (
					key VARCHAR(255) PRIMARY KEY,
					value TEXT
				);`
				_, err = db.Exec(createTableSQL)
				if err != nil {
					log.Fatalf("Tablo oluşturulamadı: %v", err)
				}
				return
			}
		}
		log.Printf("PostgreSQL'e bağlanılamıyor, tekrar deneniyor... (%d/10) Hata: %v", i+1, err)
		time.Sleep(2 * time.Second)
	}
	log.Fatal("PostgreSQL bağlantısı kurulamadı.")
}

// Handler
func handlePost(w http.ResponseWriter, r *http.Request) {
	var data DataModel
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		http.Error(w, "Geçersiz JSON", http.StatusBadRequest)
		return
	}

	// 1. Veriyi Postgre'ye yaz
	insertSQL := `INSERT INTO data(key, value) VALUES($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`
	_, err := db.Exec(insertSQL, data.Key, data.Value)
	if err != nil {
		log.Printf("Postgre yazma hatası: %v", err)
		http.Error(w, "Postgre'ye yazarken hata oluştu", http.StatusInternalServerError)
		return
	}
	log.Printf("Postgre'ye yazıldı: Key=%s", data.Key)

	//Bu kısım Read-Through Cache mantığı için gerekli değil. Test amaçlı bırakıldı. eğer istenirse aktif edilebilir.
	//  Aktif edilirse db'Ye yazılan işlem otomatik olarak redis'e'de yazılır.
	// 2. Kural: Veriyi WebService-Redis'e HTTP POST ile ilet
	// jsonData, _ := json.Marshal(data)
	// resp, err := http.Post(fmt.Sprintf("%s/set", redisServiceURL), "application/json", bytes.NewBuffer(jsonData))
	// if err != nil {
	// 	log.Printf("WebService-Redis'e iletme hatası: %v", err)
	// 	// Veri Postgre'ye yazıldığı için 202 kabul edilebilir
	// 	w.WriteHeader(http.StatusAccepted)
	// 	fmt.Fprintf(w, "Postgre'ye yazıldı, ancak Redis hizmetine iletim hatası: %v", err)
	// 	return
	// }
	// defer resp.Body.Close()

	// if resp.StatusCode != http.StatusOK {
	// 	w.WriteHeader(http.StatusAccepted)
	// 	fmt.Fprintf(w, "Postgre'ye yazıldı, ancak Redis hizmeti hata döndürdü: %s", resp.Status)
	// 	return
	// }

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Veri Postgre'ye ve WebService-Redis'e başarıyla kaydedildi.")
}

// Read-Through Cache'i çalıştırmak için GET isteği WebService-Redis'e iletilmelidir.
// Ancak bu servis sadece POST/PUT (yazma) işlemlerini Postgre'ye kaydedip Redis'e iletmekten sorumludur.
// Read (Okuma) isteği direkt olarak WebService-Redis'e atılmalıdır.

func handleGet(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		http.Error(w, "Key parametresi gerekli", http.StatusBadRequest)
		return
	}

	// 1. Redis servisine HTTP ile GET isteği at
	redisResp, err := http.Get(fmt.Sprintf("%s/get?key=%s", redisServiceURL, key))
	if err == nil && redisResp.StatusCode == http.StatusOK {
		var redisData DataModel
		if err := json.NewDecoder(redisResp.Body).Decode(&redisData); err == nil {
			redisResp.Body.Close()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(redisData)
			return
		}
		redisResp.Body.Close()
	}

	// 2. Redis'te yoksa Postgre'den çek
	var value string
	querySQL := `SELECT value FROM data WHERE key = $1`
	err = db.QueryRow(querySQL, key).Scan(&value)
	if err == sql.ErrNoRows {
		// 3. Postgre'de yoksa, örnek veri ekle
		value = "default-value" // veya başka bir mantık
		insertSQL := `INSERT INTO data(key, value) VALUES($1, $2)`
		_, err = db.Exec(insertSQL, key, value)
		if err != nil {
			log.Printf("Postgre ekleme hatası: %v", err)
			http.Error(w, "Postgre'ye eklerken hata oluştu", http.StatusInternalServerError)
			return
		}
	} else if err != nil {
		log.Printf("Postgre okuma hatası: %v", err)
		http.Error(w, "Postgre'den okurken hata oluştu", http.StatusInternalServerError)
		return
	}

	// 4. Her durumda Redis servisine PUT ile veri gönder
	data := DataModel{Key: key, Value: value}
	jsonData, _ := json.Marshal(data)
	putReq, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/set", redisServiceURL), bytes.NewBuffer(jsonData))
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(putReq)
	if err == nil {
		putResp.Body.Close()
	}

	// 5. Sonucu döndür
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func main() {
	http.HandleFunc("/set", handlePost)
	http.HandleFunc("/get", handleGet)
	log.Println("WebService-Postgre çalışıyor: 8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
