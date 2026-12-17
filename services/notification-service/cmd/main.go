package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/smtp"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/pkg/kafka"
	"github.com/thangdoan/e-commerce/pkg/logger"
)

type orderEvent struct {
	OrderID     string `json:"order_id"`
	UserEmail   string `json:"user_email"`
	TotalAmount int64  `json:"total_amount"`
}

type paymentEvent struct {
	OrderID   string `json:"order_id"`
	PaymentID string `json:"payment_id"`
	Amount    int64  `json:"amount"`
	Provider  string `json:"provider"`
	UserEmail string `json:"user_email"`
}

func main() {
	log := logger.New("notification-service", slog.LevelInfo)
	metricsPort := config.GetEnv("METRICS_PORT", "9095")
	kafkaBrokers := strings.Split(config.GetEnv("KAFKA_BROKERS", "kafka:29092"), ",")
	smtpHost := config.GetEnv("SMTP_HOST", "mailpit")
	smtpPort := config.GetEnv("SMTP_PORT", "1025")
	smtpAddr := smtpHost + ":" + smtpPort

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	orderConsumer := kafka.NewConsumer(kafkaBrokers, "order.created", "notification-order-group", log)
	defer orderConsumer.Close()

	paymentConsumer := kafka.NewConsumer(kafkaBrokers, "payment.succeeded", "notification-payment-group", log)
	defer paymentConsumer.Close()

	go func() {
		log.Info("consuming topic order.created")
		if err := orderConsumer.Consume(ctx, func(ctx context.Context, msg kafkago.Message) error {
			var ev orderEvent
			if err := json.Unmarshal(msg.Value, &ev); err != nil {
				return err
			}
			to := ev.UserEmail
			if to == "" {
				to = "customer@example.com"
			}
			subject := fmt.Sprintf("Xác nhận đơn hàng #%s", ev.OrderID[:8])
			body := fmt.Sprintf("Đơn hàng %s của bạn đã được tạo thành công.\nTổng tiền: %d VND.\nCảm ơn bạn đã mua sắm!", ev.OrderID, ev.TotalAmount)
			return sendMail(smtpAddr, to, subject, body, log)
		}); err != nil {
			log.Error("order consumer stopped", slog.Any("error", err))
		}
	}()

	go func() {
		log.Info("consuming topic payment.succeeded")
		if err := paymentConsumer.Consume(ctx, func(ctx context.Context, msg kafkago.Message) error {
			var ev paymentEvent
			if err := json.Unmarshal(msg.Value, &ev); err != nil {
				return err
			}
			to := ev.UserEmail
			if to == "" {
				to = "customer@example.com"
			}
			subject := fmt.Sprintf("Thanh toán thành công đơn hàng #%s", ev.OrderID[:8])
			body := fmt.Sprintf("Thanh toán %d VND qua %s cho đơn hàng %s đã thành công (Mã GD: %s).", ev.Amount, ev.Provider, ev.OrderID, ev.PaymentID)
			return sendMail(smtpAddr, to, subject, body, log)
		}); err != nil {
			log.Error("payment consumer stopped", slog.Any("error", err))
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "notification-service"})
	})

	srv := &http.Server{Addr: ":" + metricsPort, Handler: mux}
	go func() {
		log.Info("notification-service health endpoint listening", slog.String("port", metricsPort))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", slog.Any("error", err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}

func sendMail(smtpAddr, to, subject, body string, log *slog.Logger) error {
	msg := fmt.Sprintf("From: noreply@ecommerce.local\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s", to, subject, body)
	if err := smtp.SendMail(smtpAddr, nil, "noreply@ecommerce.local", []string{to}, []byte(msg)); err != nil {
		log.Error("failed to send email", slog.String("to", to), slog.Any("error", err))
		return err
	}
	log.Info("sent email via mailpit", slog.String("to", to), slog.String("subject", subject))
	return nil
}
