#!/bin/bash

# Test Runner Script for Witpeek API
# This script provides convenient ways to run different test suites

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Function to print colored output
print_color() {
    color=$1
    message=$2
    echo -e "${color}${message}${NC}"
}

# Function to print usage
print_usage() {
    cat << EOF
Usage: $0 [OPTION]

Test runner for Witpeek API

OPTIONS:
    all                 Run all tests
    auth               Run authentication tests
    users              Run user management tests
    follow             Run follow system tests
    upload             Run file upload tests
    integration        Run integration tests
    coverage           Run all tests with coverage report
    race               Run tests with race detection
    benchmark          Run benchmark tests
    clean              Clean test cache
    help               Show this help message

EXAMPLES:
    $0 all                    # Run all tests
    $0 auth                   # Run only auth tests
    $0 coverage               # Run tests with coverage
    $0 race                   # Run tests with race detection

EOF
}

# Function to check if Go is installed
check_go() {
    if ! command -v go &> /dev/null; then
        print_color $RED "❌ Go is not installed or not in PATH"
        exit 1
    fi
    print_color $GREEN "✅ Go is available: $(go version)"
}

# Function to check if database is accessible
check_database() {
    print_color $YELLOW "🔍 Checking database connection..."
    
    # Try to connect to the test database
    # This is a basic check - you might want to customize this
    if command -v psql &> /dev/null; then
        if psql "postgresql://deevoe:deevoe1234@localhost:5432/witpeek_test?sslmode=disable" -c "SELECT 1;" &> /dev/null; then
            print_color $GREEN "✅ Test database is accessible"
        else
            print_color $YELLOW "⚠️  Cannot connect to test database - tests may fail"
            print_color $YELLOW "   Make sure PostgreSQL is running and witpeek_test database exists"
        fi
    else
        print_color $YELLOW "⚠️  psql not found - cannot verify database connection"
    fi
}

# Function to run tests with common flags
run_tests() {
    test_pattern=$1
    extra_flags=$2
    
    print_color $BLUE "🧪 Running tests: $test_pattern"
    
    if [ -z "$extra_flags" ]; then
        go test ./tests/ -run "$test_pattern" -v
    else
        go test ./tests/ -run "$test_pattern" -v $extra_flags
    fi
}

# Function to run all tests
run_all_tests() {
    print_color $BLUE "🧪 Running all tests..."
    go test ./tests/... -v
}

# Function to run tests with coverage
run_coverage() {
    print_color $BLUE "📊 Running tests with coverage..."
    go test ./tests/... -cover -coverprofile=coverage.out -v
    
    if [ -f coverage.out ]; then
        print_color $GREEN "📈 Coverage report generated: coverage.out"
        print_color $BLUE "🔍 Opening coverage report in browser..."
        go tool cover -html=coverage.out -o coverage.html
        
        # Try to open in browser (works on macOS and Linux)
        if command -v open &> /dev/null; then
            open coverage.html
        elif command -v xdg-open &> /dev/null; then
            xdg-open coverage.html
        else
            print_color $YELLOW "📄 Coverage report saved as coverage.html"
        fi
    fi
}

# Function to run tests with race detection
run_race() {
    print_color $BLUE "🏃 Running tests with race detection..."
    go test ./tests/... -race -v
}

# Function to run benchmark tests
run_benchmark() {
    print_color $BLUE "⏱️  Running benchmark tests..."
    go test ./tests/... -bench=. -benchmem -v
}

# Function to clean test cache
clean_cache() {
    print_color $BLUE "🧹 Cleaning test cache..."
    go clean -testcache
    if [ -f coverage.out ]; then
        rm coverage.out
        print_color $GREEN "🗑️  Removed coverage.out"
    fi
    if [ -f coverage.html ]; then
        rm coverage.html
        print_color $GREEN "🗑️  Removed coverage.html"
    fi
    print_color $GREEN "✅ Test cache cleaned"
}

# Main script logic
main() {
    if [ $# -eq 0 ]; then
        print_usage
        exit 1
    fi

    case $1 in
        "all")
            check_go
            check_database
            run_all_tests
            ;;
        "auth")
            check_go
            check_database
            run_tests ".*Auth.*"
            ;;
        "users")
            check_go
            check_database
            run_tests ".*User.*"
            ;;
        "follow")
            check_go
            check_database
            run_tests ".*Follow.*"
            ;;
        "upload")
            check_go
            check_database
            run_tests ".*Upload.*"
            ;;
        "integration")
            check_go
            check_database
            run_tests ".*Integration.*"
            ;;
        "coverage")
            check_go
            check_database
            run_coverage
            ;;
        "race")
            check_go
            check_database
            run_race
            ;;
        "benchmark")
            check_go
            check_database
            run_benchmark
            ;;
        "clean")
            clean_cache
            ;;
        "help"|"-h"|"--help")
            print_usage
            ;;
        *)
            print_color $RED "❌ Unknown option: $1"
            print_usage
            exit 1
            ;;
    esac
}

# Run the main function with all arguments
main "$@"
