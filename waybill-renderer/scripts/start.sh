#!/bin/bash

echo "Starting Waybill Renderer Service..."

echo "Checking if Go is installed..."
if ! command -v go &> /dev/null; then
    echo "Go is not installed. Please install Go first."
    exit 1
fi

echo "Downloading dependencies..."
cd /Users/kl/Documents/trae_projects1/am2/waybill-renderer
go mod download

echo "Starting Redis (using Docker)..."
if ! docker ps -q -f name=waybill-redis | grep -q .; then
    if docker ps -aq -f name=waybill-redis | grep -q .; then
        docker start waybill-redis
    else
        docker run -d --name waybill-redis -p 6379:6379 redis:7-alpine
    fi
fi

sleep 3

echo "Starting Waybill Service..."
cd cmd/waybill-service && go run main.go &
SERVICE_PID=$!

echo ""
echo "Service started!"
echo "Waybill Service: http://localhost:8082"
echo "Redis: localhost:6379"
echo ""
echo "Press Ctrl+C to stop service"

trap "kill $SERVICE_PID; echo 'Stopping service...'; exit" INT

wait
