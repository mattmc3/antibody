package bundle

import (
	"strings"

	"github.com/mattmc3/antibody/project"
)

type deferBundle struct {
	Project project.Project
	// Options are zsh-defer flags, eg: -t 1, spliced before source.
	Options string
}

func (bundle deferBundle) Get() (result string, err error) {
	result, err = zshBundle{Project: bundle.Project}.Get()
	if err != nil || result == "" {
		return result, err
	}
	prefix := "zsh-defer "
	if bundle.Options != "" {
		prefix += bundle.Options + " "
	}
	lines := strings.Split(result, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "source ") {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n"), nil
}
