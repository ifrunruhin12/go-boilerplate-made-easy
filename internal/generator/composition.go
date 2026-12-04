package generator

import (
	"fmt"

	"go-boiletplate-made-easy/internal/config"
)

type artifactSpec struct {
	path, template, feature string
}

type resourceArtifacts struct {
	resource config.Resource
	version  int
	specs    []artifactSpec
}

const ResourceRegistryPath = "internal/server/resources_gen.go"

func projectArtifacts(p config.Project) []artifactSpec {
	specs := []artifactSpec{
		{"AGENTS.md", "base/AGENTS.md", "core"},
		{"go.mod", "base/go.mod", "core"}, {"cmd/server/main.go", "base/main.go", "core"},
		{"internal/config/config.go", "base/config.go", "core"}, {"internal/config/config_test.go", "base/config_test.go", "core"},
		{"internal/api/api.go", "base/api.go", "core"}, {"internal/api/api_test.go", "base/api_test.go", "core"},
		{"README.md", "base/README.md", "core"}, {".env.example", "base/env", "core"}, {".gitignore", "base/gitignore", "core"}, {"GBME-LICENSE.txt", "base/license", "core"}, {"Makefile", "base/Makefile", "core"},
		{"internal/server/server.go", p.HTTP + "/server.go", "http"},
		{"internal/server/server_test.go", p.HTTP + "/server_test.go", "http"},
		{ResourceRegistryPath, p.HTTP + "/routes.go", "http"},
	}
	if p.OpenAPI {
		specs = append(specs, artifactSpec{"openapi.json", "openapi/openapi.json", "openapi"}, artifactSpec{"internal/server/openapi.go", "openapi/openapi.go", "openapi"}, artifactSpec{"internal/server/openapi_test.go", "openapi/openapi_test.go", "openapi"})
	}
	if p.Database == "postgres" {
		specs = append(specs, artifactSpec{"internal/database/database.go", "postgres/database.go", "database"}, artifactSpec{"internal/database/database_test.go", "postgres/database_test.go", "database"}, artifactSpec{"migrations/000001_notes.up.sql", "postgres/notes.up.sql", "database"}, artifactSpec{"migrations/000001_notes.down.sql", "postgres/notes.down.sql", "database"}, artifactSpec{"internal/database/notes.go", "postgres/notes.go", "database"})
	}
	if p.Redis {
		specs = append(specs, artifactSpec{"internal/cache/cache.go", "redis/cache.go", "redis"}, artifactSpec{"internal/cache/cache_test.go", "redis/cache_test.go", "redis"})
	}
	if p.Docker {
		specs = append(specs, artifactSpec{"Dockerfile", "docker/Dockerfile", "docker"}, artifactSpec{"compose.yaml", "docker/compose.yaml", "docker"}, artifactSpec{".dockerignore", "docker/dockerignore", "docker"})
	}
	return specs
}

// ResourceMigrationVersion returns the version used by composition, including
// the historical fallback for manifests without a recorded version.
func ResourceMigrationVersion(r config.Resource, index int) int {
	if r.MigrationVersion == 0 {
		return index + 2
	}
	return r.MigrationVersion
}

func resourceArtifactSpecs(p config.Project, resources []config.Resource) []resourceArtifacts {
	sets := make([]resourceArtifacts, 0, len(resources))
	for i, r := range resources {
		feature := "resource:" + r.Name
		dir := "internal/" + r.Name + "/"
		set := resourceArtifacts{resource: r, version: ResourceMigrationVersion(r, i), specs: []artifactSpec{
			{dir + "model.go", "resource/model.go", feature},
			{dir + "service.go", "resource/service.go", feature},
			{dir + "service_test.go", "resource/service_test.go", feature},
			{dir + "handler.go", p.HTTP + "/handler.go", feature},
			{dir + "handler_test.go", p.HTTP + "/handler_test.go", feature},
		}}
		if r.Persistent {
			set.specs = append(set.specs,
				artifactSpec{dir + "repository.go", "resource/repository.go", feature},
				artifactSpec{dir + "repository_test.go", "resource/repository_test.go", feature},
			)
			for _, direction := range []string{"up", "down"} {
				path := fmt.Sprintf("migrations/%06d_%s.%s.sql", set.version, r.Name, direction)
				set.specs = append(set.specs, artifactSpec{path, "resource/" + direction + ".sql", feature})
			}
		}
		sets = append(sets, set)
	}
	return sets
}

// ExpectedArtifacts maps composed paths to their generating features without
// rendering templates or assuming anything about their current contents.
func ExpectedArtifacts(p config.Project, resources []config.Resource) map[string]string {
	paths := map[string]string{}
	for _, spec := range projectArtifacts(p) {
		paths[spec.path] = spec.feature
	}
	for _, set := range resourceArtifactSpecs(p, resources) {
		for _, spec := range set.specs {
			paths[spec.path] = spec.feature
		}
	}
	return paths
}

// ExpectedFeatures is the registry used to write manifest composition metadata.
func ExpectedFeatures(p config.Project, rs []config.Resource) map[string]Feature {
	features := map[string]Feature{"core": {}, "http": {Requires: []string{"core"}}}
	if p.HTTP == "gin" {
		features["http"] = Feature{Dependencies: []string{"github.com/gin-gonic/gin"}, Requires: []string{"core"}}
	}
	if p.HTTP == "fiber" {
		features["http"] = Feature{Dependencies: []string{"github.com/gofiber/fiber/v2"}, Requires: []string{"core"}}
	}
	if p.Database == "postgres" {
		features["database"] = Feature{Dependencies: []string{"github.com/jackc/pgx/v5"}, Requires: []string{"core"}}
	}
	if p.Redis {
		features["redis"] = Feature{Dependencies: []string{"github.com/redis/go-redis/v9"}, Requires: []string{"core"}}
	}
	if p.Docker {
		features["docker"] = Feature{Requires: []string{"core"}}
	}
	if p.OpenAPI {
		shared := []string{"cmd/server/main.go", "internal/config/config.go", "internal/config/config_test.go", "internal/server/server.go", "internal/server/server_test.go", "go.mod", ".env.example", "README.md", "openapi.json"}
		if p.Docker {
			shared = append(shared, "Dockerfile", "compose.yaml")
		}
		features["openapi"] = Feature{Requires: []string{"core"}, SharedFiles: shared}
	}
	for _, r := range rs {
		req := []string{"http"}
		if r.Persistent {
			req = append(req, "database")
		}
		features["resource:"+r.Name] = Feature{Requires: req}
	}
	for _, name := range []string{"database", "redis"} {
		if feature, ok := features[name]; ok {
			feature.SharedFiles = []string{"cmd/server/main.go", "internal/config/config.go", "internal/config/config_test.go", "internal/server/server.go", "internal/server/server_test.go", "go.mod", ".env.example", "README.md"}
			if p.Docker {
				feature.SharedFiles = append(feature.SharedFiles, "Dockerfile", "compose.yaml")
			}
			features[name] = feature
		}
	}
	for _, r := range rs {
		feature := features["resource:"+r.Name]
		feature.SharedFiles = []string{ResourceRegistryPath, "AGENTS.md"}
		if p.OpenAPI {
			feature.SharedFiles = append(feature.SharedFiles, "openapi.json", "internal/server/openapi.go")
		}
		features["resource:"+r.Name] = feature
	}
	return features
}
