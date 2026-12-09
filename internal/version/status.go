package version

import "github.com/AleksZyro/DepRadar/internal/model"

// Classify compares a documented baseline with an eligible stable release.
func Classify(eco model.Ecosystem, name, current, latest string) (model.Status, string) {
	newer, valid := parse(eco, name, latest)
	if !valid || !newer.stable {
		return model.Unknown, "no eligible stable release"
	}
	if current == "" {
		return model.Unknown, "no exact version or comparable baseline"
	}
	older, valid := parse(eco, name, current)
	if !valid {
		return model.Unknown, "invalid baseline version"
	}
	if newer.compare(older) <= 0 {
		return model.UpToDate, ""
	}
	if older.epoch != newer.epoch || len(older.core) > 3 || len(newer.core) > 3 {
		return model.Update, ""
	}
	for i, status := range []model.Status{model.Major, model.Minor, model.Patch} {
		if component(older.core, i) != component(newer.core, i) {
			return status, ""
		}
	}
	return model.Update, ""
}

func component(parts []string, index int) string {
	if index >= len(parts) {
		return "0"
	}
	return parts[index]
}
