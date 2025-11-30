# 🚀 Go Microservice Cache Mimarisi (PoC)

Bu proje, modern bir dağıtık sistemin temelini oluşturan **Write-Through** ve **Read-Through** önbellekleme (caching) stratejilerini Go microservice'leri, PostgreSQL ve Redis kullanarak kanıtlayan (Proof of Concept) bir çalışmadır.

## 🎯 Proje Amacı

Temel amaç, iki farklı microservice aracılığıyla veri yazma ve okuma sorumluluklarını ayırarak (Separation of Concerns) yüksek performanslı ve tutarlı bir veri akışı sağlamaktır. Bu mimari, veritabanı üzerindeki yükü azaltmayı ve veri erişim hızını artırmayı hedefler.

## 🧱 Mimari Bileşenler

Proje, Docker Compose üzerinde çalışan 5 ana bileşenden oluşur:

| Bileşen | Teknoloji | Rolü | Dış Port | Container Adı |
| :--- | :--- | :--- | :--- | :--- |
| **WebService-Postgre (WSP)** | Go, Gin | **Yazma** sorumluluğu. Veriyi DB'ye kaydeder ve Redis servisini tetikler (Write-Through). | `8081` | `webservice-postgre` |
| **WebService-Redis (WSR)** | Go, Gin | **Okuma** ve **Önbellekleme** sorumluluğu. Redis'ten okur (Read-Through). | `8082` | `webservice-redis` |
| **PostgreSQL** | `postgres:14-alpine` | Projenin **Kalıcı Veri Deposu** (Single Source of Truth). | `5433` | `postgres` |
| **Redis** | `redis:6-alpine` | Projenin **Hızlı Önbellek** Katmanı. | N/A | `redis` |
| **Test Client Service** | Go, Gin | Postman/cURL testlerini yöneten **harici** test sunucusu. | `9090` | N/A |

---

## ⚙️ Veri Akışı Mekanizmaları

### 1. Write-Through (Yazma Akışı)

Bu desen, **veri tutarlılığını** garanti eder.

1.  **POST İsteği** $\rightarrow$ `WebService-Postgre:8081/set`
2.  `WebService-Postgre` veriyi **PostgreSQL'e** kalıcı olarak kaydeder.
3.  `WebService-Postgre`, iç HTTP isteği ile **WebService-Redis**'i tetikler.
4.  `WebService-Redis` veriyi **Redis'e** yazar. **(DB ve Cache aynı anda güncellenir)**

### 2. Read-Through (Okuma Akışı)

Bu desen, **performansı** optimize eder.

1.  **GET İsteği** $\rightarrow$ `WebService-Redis:8082/get`
2.  `WebService-Redis` veriyi **Redis'te** arar.
3.  **Cache Hit:** Veri Redis'te varsa anında geri döner.
4.  **Cache Miss:** Veri yoksa, Postgre servisine sorgu atar, veriyi çeker, Redis'e yazar ve client'a geri döner. **(Önbellek otomatik doldurulur)**

---

## 🕸️ Servis İzolasyonu ve Network Yapısı

- Her servis sadece kendi veritabanına doğrudan erişebilir:
  - `webservice-postgre` sadece PostgreSQL'e erişebilir.
  - `webservice-redis` sadece Redis'e erişebilir.
- Servisler birbirlerinin veritabanına erişemez, veri paylaşımı sadece HTTP API ile yapılır.
- Docker Compose'da üç ayrı network tanımlanmıştır:
  - `postgre-net`: PostgreSQL ve webservice-postgre
  - `redis-net`: Redis ve webservice-redis
  - `backend-net`: webservice-postgre ve webservice-redis (servisler arası HTTP iletişimi için)

## 🔄 Veri Akışı (Senaryo)

**Postgre servisine GET isteği geldiğinde:**
1. Redis servisine HTTP ile sorgu atılır.
2. Redis'te veri varsa, Redis'ten gelen cevap döndürülür.
3. Redis'te yoksa, PostgreSQL'den veri çekilir.
4. PostgreSQL'de de yoksa, veri eklenir.
5. Her durumda elde edilen veri Redis servisine PUT ile gönderilir (cache güncellenir).
6. Sonuç client'a döndürülür.

Bu yapı mikroservis mimarisinde veri sorumluluğu ve izolasyonunu sağlar. Her servis kendi verisinden sorumludur, diğer servislerin veritabanına erişemez.

---

## 🔗 Dış Ağdan Docker'a Erişim: Port Yönlendirme Mekanizması

Harici client (Postman/cURL/Go client) uygulamalarının Docker Compose içindeki izole servislere erişimi, **Port Yönlendirme (Port Mapping)** mekanizmasıyla sağlanır.

### Temel Prensip: Host $\rightarrow$ Container Port Mapping

* Client, **Host (Ana Bilgisayar)** üzerindeki yayımlanmış porta (Örn: `8081`) istek gönderir.
* Docker Engine, bu isteği yakalar ve onu `docker-compose.yml` dosyasında tanımlanan ilgili container'ın **içindeki porta** (Örn: `8080`) iletir.

| Servis | `ports` Tanımı | Client Erişim Adresi | Açıklama |
| :--- | :--- | :--- | :--- |
| **WebService-Postgre** | `"8081:8080"` | `http://localhost:8081` | Host 8081 $\rightarrow$ Container 8080 |

> **⚠️ Erişim Notu:** Testlerde `localhost` yerine **`127.0.0.1`** (IPv4 döngü adresi) kullanılması, bazı sistemlerde Docker ağ katmanında oluşabilecek IPv6/IPv4 çakışmalarını önlemek için daha güvenilir bir yöntemdir.

---

## 🛠️ Kurulum ve Çalıştırma

### Gereksinimler

* Docker ve Docker Compose
* Go (Test Client Service'i çalıştırmak için)

### Adım 1: Servisleri Başlatma

Projenin ana dizininde tüm microservice'leri ve veritabanlarını başlatın:

```bash
docker compose up --build -d
```