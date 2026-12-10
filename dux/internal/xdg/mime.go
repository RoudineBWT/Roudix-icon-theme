package xdg

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/duxlabs-dev/dux-icons/internal/raster"
)

// MimeGenericIcons maps MIME types (e.g. "application/pdf") to generic icon names from the shared MIME database.
func MimeGenericIcons(dirs *Dirs) map[string]string {
	generic := make(map[string]string)
	types := make(map[string]bool)
	aliases := make(map[string]string)

	for _, base := range dirs.Data {
		mimeDir := filepath.Join(base, "mime")
		for _, name := range MIMEFiles {
			raw, err := raster.ReadSource(filepath.Join(mimeDir, name))
			if err != nil {
				continue
			}
			text := strings.ToValidUTF8(string(raw), "\ufffd")
			text = strings.ReplaceAll(text, "\r\n", "\n")
			text = strings.ReplaceAll(text, "\r", "\n")

			for _, line := range strings.Split(text, "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				switch name {
				case "generic-icons":
					kind, icon, ok := strings.Cut(line, ":")
					if ok && icon != "" {
						k := strings.TrimSpace(kind)
						if _, exists := generic[k]; !exists {
							generic[k] = strings.TrimSpace(icon)
						}
					}
				case "types":
					types[line] = true
				default:
					alias, target, ok := strings.Cut(line, " ")
					if ok && target != "" {
						a := strings.TrimSpace(alias)
						if _, exists := aliases[a]; !exists {
							aliases[a] = strings.TrimSpace(target)
						}
					}
				}
			}
		}
	}

	all := make(map[string]bool, len(types)+len(generic)+len(aliases))
	for k := range types {
		all[k] = true
	}
	for k := range generic {
		all[k] = true
	}
	for k := range aliases {
		all[k] = true
	}
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	result := make(map[string]string, len(keys))
	for _, kind := range keys {
		canonical := kind
		if target, ok := aliases[kind]; ok {
			canonical = target
		}
		media, _, ok := strings.Cut(canonical, "/")
		if !ok || !strings.Contains(kind, "/") {
			continue
		}
		if g := generic[canonical]; g != "" {
			result[kind] = g
		} else {
			result[kind] = media + "-x-generic"
		}
	}
	return result
}
