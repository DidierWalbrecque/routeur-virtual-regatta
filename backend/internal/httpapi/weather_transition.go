package httpapi

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/DidierWalbrecque/routeur-virtual-regatta/backend/internal/weather"
)

// weatherTransition est la bascule du jeu vers le run le plus récent d'une
// liste de fichiers, avec les échéances conservées du run précédent.
type weatherTransition struct {
	weather.RunTransition
	PreviousFiles []string
	from          time.Time
}

// weatherTransitionFor cherche la bascule qui concerne ces fichiers. Nil quand
// ils ne viennent pas du watcher (choix manuel) ou que le run précédent n'est
// pas sur disque : le run récent est alors utilisé seul.
func weatherTransitionFor(files []string, status weather.GFSWatcherStatus) *weatherTransition {
	newest, directory := "", ""
	for _, path := range files {
		run, _, ok := gribFileValidity(path)
		if !ok {
			return nil
		}
		if run > newest {
			newest, directory = run, filepath.Dir(path)
		}
	}
	var run weather.GFSForecastRequest
	switch {
	case newest == "":
		return nil
	case newest == runLabel(status.Active.Run):
		run = status.Active.Run
	case status.HasTarget && newest == runLabel(status.Target.Run):
		run = status.Target.Run
	default:
		return nil
	}
	transition, err := weather.RunTransitionFor(run)
	if err != nil {
		return nil
	}
	result := &weatherTransition{RunTransition: transition}
	for _, request := range transition.PreviousRequests() {
		path := filepath.Join(directory, request.LocalFileName())
		if _, err := os.Stat(path); err != nil {
			return nil
		}
		if result.from.IsZero() || request.ValidAt().Before(result.from) {
			result.from = request.ValidAt()
		}
		result.PreviousFiles = append(result.PreviousFiles, path)
	}
	return result
}

// affects indique qu'un calcul sur cette période lit du vent du run précédent.
func (transition *weatherTransition) affects(start, end time.Time) bool {
	return transition != nil && start.Before(transition.End) && !end.Before(transition.from)
}

// loadRouteWeather charge le vent d'un calcul, bascule du jeu comprise.
func loadRouteWeather(files []string, transition *weatherTransition, start, end time.Time) (weather.WeatherProvider, cacheLoadStats, error) {
	if !transition.affects(start, end) {
		return loadWeatherProviderForRequest(files...)
	}
	log.Printf("[GRIB] bascule du jeu : run %s jusqu'au %s, mélange jusqu'au %s, puis run %s",
		runLabel(transition.Previous), transition.Start.Format(gribLogTime),
		transition.End.Format(gribLogTime), runLabel(transition.Run))
	grids, stats, err := loadCachedGrids(append(append([]string(nil), files...), transition.PreviousFiles...))
	if err != nil {
		return nil, stats, err
	}
	provider, err := transitionProvider(transition, grids, len(files))
	return provider, stats, err
}

// transitionProvider sépare les grilles : les `count` premières sont celles du
// run récent, les suivantes celles du run précédent.
func transitionProvider(transition *weatherTransition, grids []weather.GRIB2WindGrid, count int) (weather.WeatherProvider, error) {
	latest, err := weather.NewGRIB2WeatherProvider(grids[:count]...)
	if err != nil {
		return nil, err
	}
	previous, err := weather.NewGRIB2WeatherProvider(grids[count:]...)
	if err != nil {
		return nil, fmt.Errorf("run précédent : %w", err)
	}
	return weather.NewRunTransitionProvider(transition.RunTransition, previous, latest)
}
