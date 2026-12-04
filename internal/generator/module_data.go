package generator

import (
	"bytes"
	"embed"
	"fmt"

	"go-boiletplate-made-easy/internal/config"
)

//go:embed moduledata
var moduleData embed.FS

const moduleDataSeed = "example.com/gbme-module"

func moduleDataName(p config.Project) string {
	if p.HTTP == "stdlib" && p.Database == "none" && !p.Redis {
		return ""
	}
	name := p.HTTP + "-" + p.Database
	if p.Redis {
		name += "-redis"
	}
	return name
}

func applyModuleData(p config.Project, files map[string]artifact) error {
	name := moduleDataName(p)
	if name == "" {
		return nil
	}
	mod, err := moduleData.ReadFile("moduledata/" + name + ".mod")
	if err != nil {
		return fmt.Errorf("read generated module metadata: %w", err)
	}
	requirements, ok := bytes.CutPrefix(mod, []byte("module "+moduleDataSeed+"\n"))
	if !ok {
		return fmt.Errorf("invalid module directive in module data %s", name)
	}
	sum, err := moduleData.ReadFile("moduledata/" + name + ".sum")
	if err != nil {
		return fmt.Errorf("read generated module checksums: %w", err)
	}
	files["go.mod"] = artifact{append([]byte("module "+p.Module+"\n"), requirements...), "core"}
	files["go.sum"] = artifact{sum, "core"}
	return nil
}
