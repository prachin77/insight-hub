.PHONY: server proto clean help

.DEFAULT_GOAL := help

server: ## Run Go backend locally
	go run .

proto: ## Regenerate gRPC protobuf Go files from messaging.proto
	mkdir -p proto/pb
	protoc \
		--go_out=proto/pb --go_opt=paths=source_relative \
		--go-grpc_out=proto/pb --go-grpc_opt=paths=source_relative \
		-Iproto proto/messaging.proto
	@echo "✅ Protobuf files regenerated in proto/pb/"

clean: ## Remove compiled binary
	rm -f insight-hub insight-hub.exe
	@echo "✅ Build artifacts cleaned."

help: ## Show available commands
	@echo ""
	@echo "  Backend — Available Commands"
	@echo "  ────────────────────────────────────"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'
	@echo ""