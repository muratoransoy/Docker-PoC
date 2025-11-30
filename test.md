| **Beklenen Sonuç** | **Durum Kodu: `200 OK`** |
| **Postman Yanıtı** | `"Veri Postgre'ye ve WebService-Redis'e başarıyla kaydedildi."` mesajını içermelidir. |

---

### 2. Senaryo: Cache Hit (Önbellekten Okuma)

Bu istek, veriyi doğrudan Redis önbelleğinden okur. **1. Senaryo** başarılı olduğu için, veri şu an Redis'te mevcut olmalıdır.

| İstek Adı | **2. GET İşlemi (Cache Hit)** |
| :--- | :--- |
| **Hedef Servis** | WebService-Redis |
| **Method** | `GET` |
| **URL** | `http://127.0.0.1:8082/get?key=test_kullanici_id` |
| **Beklenen Sonuç** | **Durum Kodu: `200 OK`** |
| **Postman Yanıtı** | ```json
{
    "key": "test_kullanici_id",
    "value": "Postman_Test_Degeri"
}
``` |
| **Log Kontrolü** | Docker Compose loglarında `webservice-redis` için **"Cache Hit:..."** logunu görmelisiniz. |

---

### 3. Senaryo: Read-Through (Cache Miss)

Bu, projenin en kritik testidir. Öncelikle Redis'teki veriyi silerek **Cache Miss** yaratacağız ve ardından tekrar okuma isteği göndererek sistemin **PostgreSQL**'e düşüp veriyi çekip çekmediğini kontrol edeceğiz.

#### Adım 3a: Redis'teki Veriyi Manuel Silme

Bu adımı yapmak için Docker komut satırını kullanmanız gerekir.

1.  **Redis container'ına bağlanın:**
    ```bash
    docker exec -it redis redis-cli
    ```
2.  **Veriyi silin:**
    ```bash
    DEL test_kullanici_id
    ```
    *(Cevap olarak `(integer) 1` almalısınız)*
3.  **Çıkış yapın:**
    ```bash
    exit
    ```

#### Adım 3b: Cache Miss ile Okuma İsteği

Veri artık Redis'te yok, ancak PostgreSQL'de mevcut. Bu istek, Read-Through mekanizmasını tetiklemelidir.

| İstek Adı | **3. GET İşlemi (Cache Miss / Read-Through)** |
| :--- | :--- |
| **Hedef Servis** | WebService-Redis |
| **Method** | `GET` |
| **URL** | `http://127.0.0.1:8082/get?key=test_kullanici_id` |
| **Beklenen Sonuç** | **Durum Kodu: `200 OK`** (Çünkü Postgre'den çekildi) |
| **Postman Yanıtı** | ```json
{
    "key": "test_kullanici_id",
    "value": "Postman_Test_Degeri"
}
``` |
| **Log Kontrolü** | Docker Compose loglarında `webservice-redis` için **"Cache Miss:..."** ve **"Read-Through:..."** loglarını görmelisiniz. |

Bu testler, projenizin tüm Write-Through ve Read-Through mekanizmalarını Postman üzerinden başarıyla kanıtlamanızı sağlar. İyi testler!