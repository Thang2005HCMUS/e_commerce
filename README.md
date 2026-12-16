# E-Commerce Microservices (Golang)

Dự án học tập & portfolio xây dựng hệ thống E-Commerce theo kiến trúc Microservices bằng **Go 1.23**, triển khai toàn bộ hạ tầng và Observability qua **Docker Compose**.

> Xem chi tiết thiết kế kiến trúc và danh sách Docker images tại [structure.md](./structure.md).

---

## Yêu cầu môi trường

- **Docker** & **Docker Compose** (v2+)
- **Go 1.23+** (nếu chạy hoặc `go mod tidy` trực tiếp trên máy)
- **Make** (tùy chọn, giúp gõ lệnh ngắn gọn hơn)

---

## 1. Khởi chạy Hạ tầng (Databases, Redis, Kafka, MinIO, Mailpit)

```bash
# Bật toàn bộ hạ tầng dev
make infra-up

# Tắt hạ tầng
make infra-down
```

### Chạy Database Migration (tạo bảng & rollback)

```bash
# Chạy migration lên phiên bản mới nhất cho user_db, order_db, payment_db
make migrate-up

# Kiểm tra version hiện tại của từng DB
make migrate-version

# Rollback lại 1 bước cho từng DB khi cần
make migrate-user-down
make migrate-order-down
make migrate-payment-down
```

---

## 2. Khởi chạy Observability (Prometheus, Grafana, Jaeger, Loki)

```bash
# Bật cụm giám sát & tracing
make obs-up

# Tắt cụm giám sát
make obs-down
```

---

## 3. Chạy thử `test-service` (Thực hành SQL & REST API)

### Bước 1: Tạo bảng cho database `test`
```bash
make migrate-test-up
```
*(Nếu Postgres đã chạy từ trước khi thêm `CREATE DATABASE test;` vào `init-dbs.sql`, bạn tạo DB thủ công 1 lần bằng lệnh:)*
```bash
docker exec -it ecommerce-postgres psql -U postgres -c "CREATE DATABASE test;"
make migrate-test-up
```

### Bước 2: Tải dependencies Go (chạy lần đầu)
```bash
(cd pkg && go mod tidy)
(cd services/test && go mod tidy)
```

### Bước 3: Chạy `test-service`
- **Cách A — Chạy trực tiếp bằng Go (khuyên dùng khi đang code):**
  ```bash
  go run ./services/test/cmd/main.go
  ```
- **Cách B — Chạy bằng Docker:**
  ```bash
  docker compose -f deployments/docker/docker-compose.infra.yml -f deployments/docker/docker-compose.services.yml up -d --build test-service
  ```

### Bước 4: Gọi API kiểm tra (`http://localhost:8088`)
```bash
# 1. Health check
curl http://localhost:8088/health

# 2. Tạo user
curl -X POST http://localhost:8088/users \
  -H "Content-Type: application/json" \
  -d '{"username":"thang","email":"thang@example.com","age":22}'

# 3. Tạo sản phẩm
curl -X POST http://localhost:8088/products \
  -H "Content-Type: application/json" \
  -d '{"name":"Ban phim co","price":1500000,"stock":10}'

# 4. Tạo đơn hàng (tự động trừ tồn kho trong transaction)
curl -X POST http://localhost:8088/orders \
  -H "Content-Type: application/json" \
  -d '{"user_id":1,"product_id":1,"quantity":2,"note":"Giao gio hanh chinh"}'

# 5. Xem danh sách đơn hàng (JOIN 3 bảng)
curl http://localhost:8088/orders
```

---

## 4. Hạ tầng nhẹ cho Integration Test

Chạy tách biệt hoàn toàn trên RAM (`tmpfs`) và dùng port riêng (`5433`, `27018`, `6380`, `9093`, `1026`/`8026`) để không xung đột với môi trường Dev:

```bash
make test-up
make test-down
```

---

## 5. Danh sách các trang Web UI quản trị

| Công cụ | Địa chỉ | Tài khoản mặc định |
| :--- | :--- | :--- |
| **Grafana** (Metrics & Logs) | http://localhost:3000 | `admin` / `admin` |
| **Jaeger** (Distributed Tracing) | http://localhost:16686 | — |
| **Prometheus** (Metrics raw) | http://localhost:9090 | — |
| **Kafka UI** | http://localhost:8085 | — |
| **MinIO Console** (Object Storage) | http://localhost:9001 | `minioadmin` / `minioadmin` |
| **Mailpit** (Fake Email UI) | http://localhost:8025 | — |
