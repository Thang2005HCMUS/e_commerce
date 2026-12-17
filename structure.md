# Kiến trúc Hệ thống Microservices E-Commerce (Golang) — Phiên bản Học tập & CV

Tài liệu này được tinh gọn để **1 người có thể tự code hoàn chỉnh**, chạy mượt trên máy cá nhân bằng Docker, nhưng vẫn đầy đủ các pattern và công nghệ "ăn điểm" khi đưa vào CV / đi phỏng vấn Backend Go.

---

## 1. Điểm nhấn kỹ thuật cho CV (Key Highlights)

- **Giao tiếp đa giao thức**: HTTP/REST ở Gateway, **gRPC (Protobuf)** cho giao tiếp nội bộ đồng bộ, **Message Broker** cho xử lý bất đồng bộ.
- **Polyglot Persistence (Database per Service)**: Kết hợp **PostgreSQL** (dữ liệu giao dịch ACID) và **MongoDB** (dữ liệu sản phẩm linh hoạt).
- **Xử lý bài toán thực tế**:
  - Chống **Overselling** (mua vượt tồn kho) bằng Redis Distributed Lock hoặc Optimistic Locking.
  - **Idempotency Key** cho thanh toán (tránh trừ tiền 2 lần khi retry).
  - **Event-driven** (gửi email xác nhận đơn hàng bất đồng bộ).
- **Observability đầy đủ (Docker Compose)**:
  - **Metrics**: Prometheus + Grafana (theo dõi RPS, Latency, Error Rate).
  - **Distributed Tracing**: OpenTelemetry + Jaeger (vẽ dấu vết request đi qua từng service).
  - **Centralized Logging**: Grafana Loki + Promtail (gom log tất cả container về một chỗ trên Grafana).

---

## 2. Danh sách Go Microservices (6 Services tinh gọn)

Thay vì tách quá nhỏ gây quá tải, hệ thống gồm **6 services** cốt lõi:

| STT | Service | Vai trò & Trách nhiệm chính | Giao tiếp | Database / Storage |
| :-- | :--- | :--- | :--- | :--- |
| 1 | **`api-gateway`** | Điểm vào duy nhất. Routing HTTP → gRPC, xác thực JWT, Rate Limiting. | HTTP (Gin/Fiber) → gRPC | Redis (Rate limit) |
| 2 | **`user-service`** | Đăng ký, đăng nhập, cấp JWT & Refresh Token, quản lý thông tin user & địa chỉ. | gRPC Server | PostgreSQL (`user_db`), Redis |
| 3 | **`product-service`** | Quản lý sản phẩm, danh mục, biến thể (SKU), **tồn kho (Inventory)** và tìm kiếm cơ bản. | gRPC Server | MongoDB (`product_db`), Redis (Cache/Lock), MinIO |
| 4 | **`order-service`** | Quản lý **giỏ hàng (Cart)** và vòng đời đơn hàng (Pending → Paid → Cancelled). Gọi gRPC sang `product-service` để giữ/trừ kho. | gRPC Server + Producer | PostgreSQL (`order_db`), Redis (Cart) |
| 5 | **`payment-service`** | Giả lập cổng thanh toán (Mock VNPay/Stripe), xử lý callback/webhook, đảm bảo Idempotency. | gRPC Server + Producer | PostgreSQL (`payment_db`) |
| 6 | **`notification-service`** | Lắng nghe event (`OrderCreated`, `PaymentSuccess`) để gửi email xác nhận đơn hàng. | Consumer (Async) | Không cần DB (hoặc log console) |

---

## 3. Hệ thống hạ tầng & Docker Images (Tối ưu cho máy cá nhân)

Tổng RAM tiêu thụ khi chạy toàn bộ hạ tầng dưới đây chỉ khoảng **1.5GB – 2.5GB**.

### 3.1. Databases & Cache

| Hệ thống | Mục đích sử dụng | Docker Image | Ghi chú |
| :--- | :--- | :--- | :--- |
| **PostgreSQL** | Lưu dữ liệu cho `user`, `order`, `payment`. | `postgres:16-alpine` | Chỉ chạy **1 container**, tạo 3 database riêng (`user_db`, `order_db`, `payment_db`) để tiết kiệm RAM. |
| **MongoDB** | Lưu dữ liệu sản phẩm cho `product-service`. | `mongo:7.0` | Thể hiện khả năng dùng cả SQL và NoSQL trong cùng hệ thống. |
| **Redis** | Lưu giỏ hàng, cache sản phẩm, Rate Limit, Distributed Lock (chống overselling). | `redis:7-alpine` | Cực nhẹ (~20MB RAM). |

### 3.2. Message Broker (Event Streaming)

| Hệ thống | Mục đích sử dụng | Docker Image | Ghi chú |
| :--- | :--- | :--- | :--- |
| **Apache Kafka** | Event streaming giữa các service (`order.created`, `payment.succeeded`, `payment.failed`). | `apache/kafka:3.7.0` | Chạy chế độ **KRaft** (không cần Zookeeper). Dùng kèm thư viện `segmentio/kafka-go` hoặc `IBM/sarama`. |
| **Kafka UI** | Giao diện web quản lý Topic, Partition, Consumer Group và xem Message. | `provectuslabs/kafka-ui:latest` | Truy cập tại port `8080` để debug event khi phát triển. |

### 3.3. Giám sát & Truy vết (Observability Stack)

Chạy hoàn toàn qua Docker Compose (có thể tách thành profile `obs` để bật/tắt linh hoạt bằng `docker compose --profile obs up -d`):

| Hệ thống | Mục đích sử dụng | Docker Image | Ghi chú |
| :--- | :--- | :--- | :--- |
| **Prometheus** | Thu thập metrics (RPS, Latency, Go runtime, DB pool) từ các services qua `/metrics`. | `prom/prometheus:v2.52.0` | Kết hợp thư viện `prometheus/client_golang`. |
| **Grafana** | Dashboard trực quan hóa cả Metrics (từ Prometheus) và Logs (từ Loki). | `grafana/grafana:11.0.0` | Giao diện web tại port `3000`. |
| **Jaeger** | Distributed Tracing (xem biểu đồ thời gian request chạy qua từng service). | `jaegertracing/all-in-one:1.57` | Gắn OpenTelemetry vào Go, mở UI tại port `16686`. |
| **Grafana Loki** | Lưu trữ và tìm kiếm log tập trung cho tất cả microservices. | `grafana/loki:3.0.0` | Nhẹ hơn ELK Stack rất nhiều, xem log trực tiếp trên Grafana. |
| **Promtail** | Agent đọc log từ các Docker container và đẩy về Loki. | `grafana/promtail:3.0.0` | Cấu hình mount `/var/run/docker.sock` trong Docker Compose. |

### 3.4. Tiện ích Dev & Demo

| Hệ thống | Mục đích sử dụng | Docker Image | Ghi chú |
| :--- | :--- | :--- | :--- |
| **Mailpit** | Fake SMTP Server để nhận và xem email xác nhận đơn hàng ngay trên trình duyệt. | `axllent/mailpit:latest` | Cực nhẹ, không cần cấu hình Gmail thật. Xem email tại port `8025`. |
| **MinIO** *(Tùy chọn)* | Lưu trữ ảnh sản phẩm (giả lập AWS S3 ở local). | `cgr.dev/chainguard/minio:latest` | Có Web UI upload/xem ảnh, code dùng AWS SDK v2 chuẩn. |
| **Elasticsearch** | Full-text search & lọc sản phẩm (đồng bộ từ `product-service`). | `docker.elastic.co/elasticsearch/elasticsearch:8.13.4` | Chạy `single-node`, tắt security ở local, port `9200`. |

> **Các thành phần đã lược bỏ:** Kubernetes (toàn bộ chạy qua `docker-compose.yml`), Kong/Traefik (tự viết `api-gateway` bằng Go sẽ học được nhiều hơn).

---

## 4. Cấu trúc thư mục dự án (Monorepo với `go.work`)

```text
e-commerce/
├── README.md                    # Mô tả kiến trúc, cách chạy, ảnh chụp màn hình demo (rất quan trọng cho CV)
├── structure.md
├── go.work                      # Go Workspaces kết nối các modules
├── Makefile                     # Lệnh tắt: make up, make down, make proto, make run
├── docker-compose.yml           # Hạ tầng + Observability (dùng profiles để bật/tắt obs)
├── deployments/
│   └── obs/                     # File config cho Prometheus, Loki, Promtail, Grafana
├── proto/                       # File .proto và code gRPC sinh ra
│   ├── user/
│   ├── product/
│   ├── order/
│   └── payment/
├── pkg/                         # Code dùng chung giữa các service
│   ├── config/                  # Đọc biến môi trường (viper/env)
│   ├── jwt/                     # Tạo & verify JWT
│   ├── logger/                  # Structured logging (zap/slog)
│   └── tracing/                 # Khởi tạo OpenTelemetry -> Jaeger
└── services/
    ├── api-gateway/
    ├── user-service/
    ├── product-service/
    ├── order-service/
    ├── payment-service/
    └── notification-service/
```

---

## 5. Lộ trình code gợi ý (Từng bước hoàn thiện)

1. **Bước 1 (Khung sườn & Auth):** Dựng `docker-compose.yml` với Postgres + Redis. Viết `pkg/`, `proto/user`, `user-service` và `api-gateway` (đăng ký, đăng nhập, middleware JWT).
2. **Bước 2 (Sản phẩm & Tồn kho):** Thêm MongoDB (và MinIO nếu muốn) vào Docker. Viết `product-service` (CRUD sản phẩm, quản lý tồn kho).
3. **Bước 3 (Giỏ hàng & Đặt hàng):** Viết `order-service` (giỏ hàng trên Redis, tạo đơn hàng, gọi gRPC `product-service` để trừ kho có lock Redis).
4. **Bước 4 (Thanh toán & Event-Driven với Kafka):** Thêm Kafka (KRaft) + Kafka UI + Mailpit. Viết `payment-service` (mock thanh toán + idempotency + publish event) và `notification-service` (Kafka consumer gửi email qua Mailpit).
5. **Bước 5 (Observability & Đánh bóng CV):** Tích hợp Prometheus (`/metrics`), OpenTelemetry + Jaeger Tracing, Loki + Promtail gom log về Grafana; viết Unit Test cho logic quan trọng (trừ kho, tạo đơn) và hoàn thiện `README.md` kèm ảnh chụp Dashboard.
