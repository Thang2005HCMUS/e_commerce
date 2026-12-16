module github.com/thangdoan/e-commerce/services/test

go 1.23

require (
	github.com/jackc/pgx/v5 v5.7.1
	github.com/thangdoan/e-commerce/pkg v0.0.0
)

replace github.com/thangdoan/e-commerce/pkg => ../../pkg
