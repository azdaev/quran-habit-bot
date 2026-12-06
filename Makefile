.PHONY: lint fmt test build clean help images

# Форматирование кода
fmt:
	@echo "Formatting shared readingday code..."
	@cd readingday && gofmt -s -w .
	@echo "Formatting bot code..."
	@cd bot && gofmt -s -w .
	@echo "Formatting backend code..."
	@cd backend && gofmt -s -w .
	@echo "Code formatted successfully!"

# Запуск линтера
lint:
	@echo "Running linter for readingday..."
	@cd readingday && golangci-lint run --config=../.golangci.yml --timeout=5m
	@echo "Running linter for bot..."
	@cd bot && golangci-lint run --config=../.golangci.yml --timeout=5m
	@echo "Running linter for backend..."
	@cd backend && golangci-lint run --config=../.golangci.yml --timeout=5m
	@echo "Linting completed successfully!"

# Запуск тестов
test:
	@echo "Running tests for readingday..."
	@cd readingday && go test -race ./...
	@echo "Running tests for bot..."
	@cd bot && go test -v -race -coverprofile=coverage.txt -covermode=atomic ./...
	@echo "Running tests for backend..."
	@cd backend && go test -v -race -coverprofile=coverage.txt -covermode=atomic ./...
	@echo "Running tests for frontend..."
	@cd frontend && npm test
	@echo "All tests passed!"

# Сборка проектов
build:
	@echo "Building bot..."
	@cd bot && go build -v ./cmd/main.go
	@echo "Building backend..."
	@cd backend && go build -v ./cmd/main.go
	@echo "Build completed successfully!"

# Сборка образов. Контекст — корень репозитория: readingday общий для обоих
# сервисов и обязан попасть в контекст. Прогонять перед тем, как трогать деплой:
# host-side go build/test проходят даже когда образ не собирается.
images:
	@echo "Building bot image..."
	@docker build -f bot/Dockerfile -t quran-habit-bot:local .
	@echo "Building backend image..."
	@docker build -f backend/Dockerfile -t quran-habit-backend:local .
	@echo "Both images built successfully!"

# Очистка сборочных артефактов
clean:
	@echo "Cleaning build artifacts..."
	@cd bot && rm -f main coverage.txt
	@cd backend && rm -f main coverage.txt
	@echo "Clean completed!"

# Справка
help:
	@echo "Available commands:"
	@echo "  make fmt    - Format code with gofmt"
	@echo "  make lint   - Run golangci-lint"
	@echo "  make test   - Run tests"
	@echo "  make build  - Build bot and backend"
	@echo "  make clean  - Clean build artifacts"
	@echo "  make images - Build bot and backend Docker images (root context)"
	@echo "  make help   - Show this help message"
