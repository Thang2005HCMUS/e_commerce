module github.com/thangdoan/e-commerce/services/product-service

go 1.23

require (
	github.com/thangdoan/e-commerce/pkg v0.0.0
	go.mongodb.org/mongo-driver v1.17.1
)

replace (
	github.com/thangdoan/e-commerce/pkg => ../../pkg
	github.com/thangdoan/e-commerce/proto => ../../proto
)
