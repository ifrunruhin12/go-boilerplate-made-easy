module example.com/gbme-module

go 1.24.0

require github.com/redis/go-redis/v9 v9.12.0

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
)

// Compatible, pinned transitive versions. Keep Go 1.24 support when upgrading.
require github.com/stretchr/testify v1.11.1 // indirect
