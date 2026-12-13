package weather

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/DidierWalbrecque/routeur-virtual-regatta/backend/internal/navigation"
)

// Virtual Regatta n'applique pas un run GFS dès sa publication : il garde le
// run précédent, puis passe progressivement au nouveau entre 6 h et 9 h après
// l'heure du run (12Z : de 18:00 à 21:00 UTC). La source (CRASH eSailing,
// juin 2026) ne dit pas si la progression est linéaire : c'est une hypothèse.
const (
	runTransitionStartDelay = 6 * time.Hour
	runTransitionEndDelay   = 9 * time.Hour
	gfsRunInterval          = 6 * time.Hour
)

// previousRunHours sont les échéances du run précédent utiles jusqu'à la fin de
// la bascule : les trois heures qui la précèdent, son début et sa fin.
var previousRunHours = []int{9, 12, 15}

// RunTransition décrit la bascule du jeu vers un run : Run est le nouveau run,
// Previous celui qu'il remplace.
type RunTransition struct {
	Run      GFSForecastRequest
	Previous GFSForecastRequest
	Start    time.Time
	End      time.Time
}

// RunTransitionFor retourne la bascule vers le run demandé.
func RunTransitionFor(run GFSForecastRequest) (RunTransition, error) {
	if run.Date.IsZero() {
		return RunTransition{}, errors.New("weather: run GFS requis pour la bascule")
	}
	run.ForecastHour = 0
	cycle := run.ValidAt()
	before := cycle.Add(-gfsRunInterval)
	previous, err := NewGFSForecastRequest(before.Format(gfsDateLayout), before.Hour(), 0)
	if err != nil {
		return RunTransition{}, err
	}
	return RunTransition{
		Run:      run,
		Previous: previous,
		Start:    cycle.Add(runTransitionStartDelay),
		End:      cycle.Add(runTransitionEndDelay),
	}, nil
}

// PreviousRequests retourne les échéances du run précédent à garder sur disque.
func (transition RunTransition) PreviousRequests() []GFSForecastRequest {
	requests := make([]GFSForecastRequest, 0, len(previousRunHours))
	for _, hour := range previousRunHours {
		request := transition.Previous
		request.ForecastHour = hour
		requests = append(requests, request)
	}
	return requests
}

// NewRunWeight retourne le poids du nouveau run dans le vent du jeu : 0 avant
// la bascule, 1 après, linéaire entre les deux.
func (transition RunTransition) NewRunWeight(instant time.Time) float64 {
	switch {
	case !instant.After(transition.Start):
		return 0
	case !instant.Before(transition.End):
		return 1
	}
	return float64(instant.Sub(transition.Start)) / float64(transition.End.Sub(transition.Start))
}

// RunTransitionProvider fournit le vent appliqué par le jeu autour d'une
// bascule : le run précédent, puis un mélange des composantes U et V, puis le
// nouveau run. Le poids dépend de l'instant demandé, donc de chaque point d'une
// route. Avant la première échéance conservée du run précédent, le nouveau run
// sert seul.
type RunTransitionProvider struct {
	transition RunTransition
	previous   *GRIB2WeatherProvider
	latest     *GRIB2WeatherProvider
}

var _ WeatherProvider = (*RunTransitionProvider)(nil)

// NewRunTransitionProvider construit le fournisseur. Le run précédent doit
// couvrir toute la bascule.
func NewRunTransitionProvider(transition RunTransition, previous, latest *GRIB2WeatherProvider) (*RunTransitionProvider, error) {
	if previous == nil || len(previous.grids) == 0 || latest == nil || len(latest.grids) == 0 {
		return nil, errors.New("weather: les deux runs sont requis pour la bascule")
	}
	first, last := previous.grids[0].ValidAt, previous.grids[len(previous.grids)-1].ValidAt
	if first.After(transition.Start) || last.Before(transition.End) {
		return nil, fmt.Errorf("weather: le run précédent [%s, %s] ne couvre pas la bascule [%s, %s]",
			first.Format(time.RFC3339), last.Format(time.RFC3339),
			transition.Start.Format(time.RFC3339), transition.End.Format(time.RFC3339))
	}
	return &RunTransitionProvider{transition: transition, previous: previous, latest: latest}, nil
}

// WindAt retourne le vent du jeu à la position et à l'instant demandés.
func (provider *RunTransitionProvider) WindAt(ctx context.Context, position navigation.Position, instant time.Time) (navigation.Wind, error) {
	if provider == nil || provider.previous == nil || provider.latest == nil {
		return navigation.Wind{}, errors.New("weather: fournisseur de bascule non initialisé")
	}
	weight := provider.transition.NewRunWeight(instant)
	if weight >= 1 || instant.Before(provider.previous.grids[0].ValidAt) {
		return provider.latest.WindAt(ctx, position, instant)
	}
	if weight <= 0 {
		return provider.previous.WindAt(ctx, position, instant)
	}
	previousU, previousV, err := provider.previous.componentsAt(ctx, position, instant)
	if err != nil {
		return navigation.Wind{}, err
	}
	latestU, latestV, err := provider.latest.componentsAt(ctx, position, instant)
	if err != nil {
		return navigation.Wind{}, err
	}
	wind, err := navigation.WindFromComponents(
		navigation.WindComponent(linearInterpolation(float64(previousU), float64(latestU), weight)),
		navigation.WindComponent(linearInterpolation(float64(previousV), float64(latestV), weight)),
	)
	if err != nil {
		return navigation.Wind{}, fmt.Errorf("weather: conversion du vent mélangé impossible: %w", err)
	}
	return wind, nil
}
