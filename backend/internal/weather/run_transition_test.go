package weather

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DidierWalbrecque/routeur-virtual-regatta/backend/internal/navigation"
)

func transitionTo12Z(t *testing.T) RunTransition {
	t.Helper()
	run, err := NewGFSForecastRequest("20261124", 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	transition, err := RunTransitionFor(run)
	if err != nil {
		t.Fatal(err)
	}
	return transition
}

func uniformGrid(validAt time.Time, u, v float32) GRIB2WindGrid {
	return GRIB2WindGrid{
		ValidAt: validAt, Width: 2, Height: 2,
		Latitudes: []float64{-45, -46}, Longitudes: []float64{173, 174},
		U: []float32{u, u, u, u}, V: []float32{v, v, v, v},
	}
}

// componentsFrom donne U et V (m/s) d'un vent en nœuds venant d'une direction.
func componentsFrom(knots, degrees float64) (float32, float32) {
	speed, angle := knots*1852/3600, degrees*math.Pi/180
	return float32(-speed * math.Sin(angle)), float32(-speed * math.Cos(angle))
}

func TestRunTransitionFollowsTheGameSchedule(t *testing.T) {
	transition := transitionTo12Z(t)
	start := time.Date(2026, 11, 24, 18, 0, 0, 0, time.UTC)
	if !transition.Start.Equal(start) || !transition.End.Equal(start.Add(3*time.Hour)) {
		t.Fatalf("bascule %v → %v", transition.Start, transition.End)
	}
	for minutes, want := range map[int]float64{-60: 0, 0: 0, 60: 1.0 / 3, 90: 0.5, 180: 1, 300: 1} {
		if got := transition.NewRunWeight(start.Add(time.Duration(minutes) * time.Minute)); math.Abs(got-want) > 1e-9 {
			t.Errorf("poids à %d min = %v, attendu %v", minutes, got, want)
		}
	}
	names := []string{"gfs.2026112406.f009.grb2", "gfs.2026112406.f012.grb2", "gfs.2026112406.f015.grb2"}
	for index, request := range transition.PreviousRequests() {
		if request.LocalFileName() != names[index] {
			t.Errorf("échéance %d = %s, attendu %s", index, request.LocalFileName(), names[index])
		}
	}

	midnight, err := NewGFSForecastRequest("20261201", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	crossing, err := RunTransitionFor(midnight)
	if err != nil || gfsRunKeyOf(crossing.Previous) != "2026113018" {
		t.Fatalf("run précédent de 00Z = %s (%v)", gfsRunKeyOf(crossing.Previous), err)
	}
}

func TestRunTransitionProviderBlendsTheTwoRuns(t *testing.T) {
	transition := transitionTo12Z(t)
	// Vents relevés le 24/11/2026 : 06Z du 117°, 12Z du 14°.
	oldU, oldV := componentsFrom(3, 117)
	newU, newV := componentsFrom(2.8, 14)
	var previousGrids, latestGrids []GRIB2WindGrid
	for _, request := range transition.PreviousRequests() {
		previousGrids = append(previousGrids, uniformGrid(request.ValidAt(), oldU, oldV))
	}
	for hour := 0; hour <= 12; hour += 3 {
		latestGrids = append(latestGrids, uniformGrid(transition.Run.ValidAt().Add(time.Duration(hour)*time.Hour), newU, newV))
	}
	previous, err := NewGRIB2WeatherProvider(previousGrids...)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := NewGRIB2WeatherProvider(latestGrids...)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := NewRunTransitionProvider(transition, previous, latest)
	if err != nil {
		t.Fatal(err)
	}
	position := navigation.Position{Latitude: -45.3, Longitude: 173.3}
	at := func(hour, minute int) navigation.Wind {
		t.Helper()
		wind, err := provider.WindAt(context.Background(), position, time.Date(2026, 11, 24, hour, minute, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		return wind
	}
	near := func(label string, got navigation.Wind, degrees float64) {
		t.Helper()
		if math.Abs(float64(got.Direction)-degrees) > 0.1 {
			t.Errorf("%s : direction %v, attendu %v", label, got.Direction, degrees)
		}
	}
	near("17:59, avant la bascule", at(17, 59), 117)
	near("18:00, début", at(18, 0), 117)
	near("21:00, fin", at(21, 0), 14)
	near("23:00, après", at(23, 0), 14)
	near("13:00, avant les échéances conservées", at(13, 0), 14)

	half := at(19, 30)
	want, err := navigation.WindFromComponents(navigation.WindComponent((oldU+newU)/2), navigation.WindComponent((oldV+newV)/2))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(half.Speed-want.Speed)) > 1e-5 {
		t.Errorf("19:30 : vitesse %v, attendu %v", half.Speed, want.Speed)
	}
	near("19:30, moitié", half, float64(want.Direction))

	// La bascule ne doit pas faire de saut à ses bornes.
	if step := math.Abs(float64(at(20, 59).Direction - at(21, 0).Direction)); step > 2 {
		t.Errorf("saut de %v° à la fin de la bascule", step)
	}
	if _, err := provider.WindAt(context.Background(), position, transition.Run.ValidAt().Add(20*time.Hour)); err == nil {
		t.Error("hors couverture, une erreur est attendue")
	}

	short, err := NewGRIB2WeatherProvider(previousGrids[:2]...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewRunTransitionProvider(transition, short, latest); err == nil {
		t.Error("un run précédent qui ne couvre pas la bascule doit être refusé")
	}
}

func TestRemoveOldGFSFilesKeepsTheTransitionForecasts(t *testing.T) {
	directory := t.TempDir()
	transition := transitionTo12Z(t)
	kept := []string{"gfs.2026112406.f009.grb2", "gfs.2026112406.f012.grb2", "gfs.2026112406.f015.grb2"}
	gone := []string{"gfs.2026112406.f006.grb2", "gfs.2026112406.f018.grb2", "gfs.2026112400.f009.grb2", "gfs.2026112400.f015.grb2"}
	for _, name := range append(append([]string(nil), kept...), gone...) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("grib"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := RemoveOldGFSFiles(directory, transition.Run); err != nil {
		t.Fatal(err)
	}
	for _, name := range kept {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Errorf("%s devrait être conservé : %v", name, err)
		}
	}
	for _, name := range gone {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Errorf("%s devrait être supprimé", name)
		}
	}
}

func TestGFSWatcherDownloadsTheMissingPreviousRun(t *testing.T) {
	for _, test := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"pendant la bascule", time.Date(2026, 11, 24, 18, 30, 0, 0, time.UTC), true},
		{"après la bascule", time.Date(2026, 11, 24, 21, 0, 0, 0, time.UTC), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			downloader := &progressiveDownloader{published: map[int]int{6: 384, 12: 384}}
			watcher := NewGFSWatcher(downloader, directory, []int{0, 3, 6}, func() time.Time { return test.now })
			if _, _, err := watcher.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			for _, request := range transitionTo12Z(t).PreviousRequests() {
				_, err := os.Stat(filepath.Join(directory, request.LocalFileName()))
				if (err == nil) != test.want {
					t.Errorf("%s présent = %v, attendu %v", request.LocalFileName(), err == nil, test.want)
				}
			}
		})
	}
}
