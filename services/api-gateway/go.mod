module github.com/thangdoan/e-commerce/services/api-gateway

go 1.23

require github.com/thangdoan/e-commerce/pkg v0.0.0

replace (
	github.com/thangdoan/e-commerce/pkg => ../../pkg
	github.com/thangdoan/e-commerce/proto => ../../proto
)
