module github.com/go-hypercube/hypercube-sms

go 1.27.3

require (
	github.com/go-hypercube/go-hypercube v0.0.0
	github.com/go-hypercube/hypercube-cache-memory v0.0.0-20260806114332-e975c82582c0
	github.com/go-hypercube/hypercube-queue-memory v0.0.0-20261003003617-851cf943d034
	github.com/mattn/go-sqlite3 v1.14.32
)

require (
	github.com/go-co-op/gocron/v2 v2.22.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.4 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/jonboulle/clockwork v0.5.0 // indirect
	github.com/nicksnyder/go-i18n/v2 v2.7.0 // indirect
	github.com/robfig/cron/v3 v3.0.1 // indirect
	golang.org/x/mod v0.41.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/go-hypercube/go-hypercube => ../go-hypercube
