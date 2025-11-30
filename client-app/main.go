package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// DataModel Postgre ve Redis için ortak veri modeli.
type DataModel struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Compose Dışı Erişim Bilgileri
const (
	// Hedef Servislerin Host Portları: "localhost" olarak güncellendi.
	// NOT: Bu, bazı sistemlerde IPv6/IPv4 çakışması nedeniyle hataya neden olabilir.
	postgreServiceURL = "http://127.0.0.1:8081"
	redisServiceURL   = "http://127.0.0.1:8082"

	// Bu test servisinin dinleyeceği port
	clientServicePort = "9090"
)

func main() {
	// Gin'i varsayılan modda başlat
	router := gin.Default()

	// Handler Tanımları: Postman'den gelecek istekleri burada yakalayacağız
	router.POST("/client/set", setHandler)
	router.GET("/client/get-redis", getRedisHandler)
	router.GET("/client/get-postgre", getPostgreHandler)

	// Sunucuyu başlat
	log.Printf("Test Client Service çalışıyor: http://localhost:%s", clientServicePort)
	if err := router.Run(":" + clientServicePort); err != nil {
		log.Fatalf("Sunucu başlatılamadı: %v", err)
	}
}

// ----------------------------------------------------------------
//
//	Write-Through POST İşlemi (Postgre servisine yönlendirir)
//
// Postman: POST http://localhost:9090/client/set
// ----------------------------------------------------------------
func setHandler(c *gin.Context) {
	var data DataModel
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON formatı hatalı"})
		return
	}

	jsonData, _ := json.Marshal(data)
	url := fmt.Sprintf("%s/set", postgreServiceURL)
	log.Printf("-> [POSTGRE'ye YÖNLENDİRME]: POST %s -> %s", url, data.Key)

	// WebService-Postgre'ye isteği gönder
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Postgre servisiyle iletişim hatası: %v", err)})
		return
	}
	defer resp.Body.Close()

	// Postgre servisinden gelen yanıtı oku ve Client'a geri ilet
	body, _ := io.ReadAll(resp.Body)
	c.Data(resp.StatusCode, resp.Header.Get("Content-Type"), body)
}

// ----------------------------------------------------------------
// Cache Okuma İşlemi (Redis servisine yönlendirir - Read-Through)
// Postman: GET http://localhost:9090/client/get-redis?key=X
// ----------------------------------------------------------------
func getRedisHandler(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "key parametresi eksik"})
		return
	}

	url := fmt.Sprintf("%s/get?key=%s", redisServiceURL, key)
	log.Printf("-> [REDIS'e YÖNLENDİRME]: GET %s", url)

	// WebService-Redis'e isteği gönder
	resp, err := http.Get(url)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Redis servisiyle iletişim hatası: %v", err)})
		return
	}
	defer resp.Body.Close()

	// Redis servisinden gelen yanıtı Client'a geri ilet
	body, _ := io.ReadAll(resp.Body)
	c.Data(resp.StatusCode, resp.Header.Get("Content-Type"), body)
}

// Doğrudan DB Okuma İşlemi (Postgre servisine yönlendirir)
// Postman: GET http://localhost:9090/client/get-postgre?key=X
// ----------------------------------------------------------------
func getPostgreHandler(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "key parametresi eksik"})
		return
	}

	// NOT: Bu endpoint'in çalışması için WebService-Postgre'de /get?key=X endpoint'i olmalıdır.
	url := fmt.Sprintf("%s/get?key=%s", postgreServiceURL, key)
	log.Printf("-> [POSTGRE'ye YÖNLENDİRME]: GET %s", url)

	// WebService-Postgre'ye isteği gönder
	resp, err := http.Get(url)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Postgre servisiyle iletişim hatası: %v", err)})
		return
	}
	defer resp.Body.Close()

	// Postgre servisinden gelen yanıtı Client'a geri ilet
	body, _ := io.ReadAll(resp.Body)
	c.Data(resp.StatusCode, resp.Header.Get("Content-Type"), body)
}
