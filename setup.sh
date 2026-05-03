#!/bin/bash

# Setup script for local development

set -e

echo "🚀 Setting up Card Game project locally..."

# Check if PostgreSQL is installed
if ! command -v psql &> /dev/null; then
    echo "❌ PostgreSQL is not installed. Please install PostgreSQL first:"
    echo "   macOS: brew install postgresql@15"
    echo "   Ubuntu: sudo apt-get install postgresql postgresql-contrib"
    echo "   Windows: Download from https://www.postgresql.org/download/"
    exit 1
fi

# Check if PostgreSQL is running
if ! pg_isready -q; then
    echo "⚠️  PostgreSQL is not running. Starting PostgreSQL..."
    # Try to start PostgreSQL (macOS with Homebrew)
    if command -v brew &> /dev/null; then
        brew services start postgresql@15 || brew services start postgresql
    else
        echo "Please start PostgreSQL manually and run this script again."
        exit 1
    fi
fi

# Database configuration
DB_NAME="cardgame"
DB_USER="postgres"
DB_PASSWORD="postgres"

echo "📦 Creating database and user..."

# Create database if it doesn't exist
psql -U "$DB_USER" -h localhost -tc "SELECT 1 FROM pg_database WHERE datname = '$DB_NAME'" | grep -q 1 || \
    psql -U "$DB_USER" -h localhost -c "CREATE DATABASE $DB_NAME"

# Run migrations (golang-migrate; same as make migrate)
export DATABASE_URL="${DATABASE_URL:-postgres://postgres:postgres@localhost:5432/${DB_NAME}?sslmode=disable}"
echo "📝 Running database migrations..."
if ! command -v migrate >/dev/null 2>&1; then
    echo "❌ golang-migrate CLI not found. Install with:"
    echo "   go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"
    exit 1
fi
migrate -path migrations -database "$DATABASE_URL" up
echo "✅ Database migrations completed"

echo ""
echo "✅ Setup complete!"
echo ""
echo "To run the server:"
echo "  go run ./cmd/server"
echo ""
echo "Or build and run:"
echo "  go build -o server ./cmd/server"
echo "  ./server"
echo ""
echo "The server will be available at: http://localhost:8080"
echo "WebSocket endpoint: ws://localhost:8080/ws?player_id=YOUR_ID"


