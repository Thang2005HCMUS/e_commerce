module github.com/thangdoan/e-commerce/services/user-service

go 1.23

require (
	github.com/jackc/pgx/v5 v5.7.1
	github.com/thangdoan/e-commerce/pkg v0.0.0
	golang.org/x/crypto v0.29.0
)

replace (
	github.com/thangdoan/e-commerce/pkg => ../../pkg
	github.com/thangdoan/e-commerce/proto => ../../proto
)
