package httpapi

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DidierWalbrecque/routeur-virtual-regatta/backend/internal/weather"
)

func TestWeatherTransitionForFindsThePreviousRun(t *testing.T) {
	directory := t.TempDir()
	status := weather.GFSWatcherStatus{Active: weather.GFSRefreshResult{Run: gfsRun(t, "20261124", 12)}}
	files := []string{
		filepath.Join(directory, "gfs.2026112412.f000.grb2"),
		filepath.Join(directory, "gfs.2026112412.f003.grb2"),
	}
	if weatherTransitionFor(files, status) != nil {
		t.Fatal("sans run précédent sur disque, aucune bascule")
	}
	for _, name := range []string{"gfs.2026112406.f009.grb2", "gfs.2026112406.f012.grb2", "gfs.2026112406.f015.grb2"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("grib"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	transition := weatherTransitionFor(files, status)
	if transition == nil || len(transition.PreviousFiles) != 3 {
		t.Fatalf("bascule = %+v", transition)
	}

	at := func(hour int) time.Time { return time.Date(2026, 11, 24, hour, 0, 0, 0, time.UTC) }
	for _, test := range []struct {
		start, end time.Time
		want       bool
	}{
		{at(17), at(20), true},
		{at(20), at(23), true},
		{at(21), at(23), false},
		{at(12), at(14), false},
	} {
		if got := transition.affects(test.start, test.end); got != test.want {
			t.Errorf("affects(%v, %v) = %v", test.start, test.end, got)
		}
	}
	var none *weatherTransition
	if none.affects(at(17), at(20)) {
		t.Error("sans bascule, rien n'est concerné")
	}

	// Fichiers choisis à la main : ni le run actif, ni le run en téléchargement.
	manual := []string{filepath.Join(directory, "gfs.2026112400.f000.grb2")}
	if weatherTransitionFor(manual, status) != nil {
		t.Error("un run choisi à la main ne doit pas être mélangé")
	}
	if weatherTransitionFor([]string{"autre.grb2"}, status) != nil {
		t.Error("un fichier inconnu ne doit pas être mélangé")
	}

	// Run en téléchargement : la bascule suit ce run dès ses premières échéances.
	downloading := weather.GFSWatcherStatus{
		Active:    weather.GFSRefreshResult{Run: gfsRun(t, "20261124", 6)},
		HasTarget: true,
		Target:    weather.GFSRunProgress{Run: gfsRun(t, "20261124", 12), Downloaded: 2, Expected: 129},
	}
	mixed := append(files, filepath.Join(directory, "gfs.2026112406.f018.grb2"))
	if found := weatherTransitionFor(mixed, downloading); found == nil || runLabel(found.Run) != "2026112412" {
		t.Errorf("bascule vers le run en téléchargement attendue, obtenu %+v", found)
	}
}
