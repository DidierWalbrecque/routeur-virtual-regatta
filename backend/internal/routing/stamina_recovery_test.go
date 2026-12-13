package routing

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/DidierWalbrecque/routeur-virtual-regatta/backend/internal/simulation"
)

func TestNextStaminaForStepRecoversDuringCalmStep(t *testing.T) {
	got, err := nextStaminaForStep(
		simulation.StaminaState{Level: 40},
		&simulation.ManeuverState{Kind: simulation.ManeuverNone},
		nil,
		30*time.Minute,
		10,
		&simulation.StaminaRecoveryRules{PointsPerHour: 12},
	)
	if err != nil {
		t.Fatalf("récupération refusée: %v", err)
	}
	if math.Abs(float64(got.Level-46)) > 1e-12 {
		t.Errorf("stamina = %.12f, attendue 46", got.Level)
	}
}

func TestNextStaminaForStepRecoversDuringConsumingManeuver(t *testing.T) {
	transition := &simulation.TransitionEvaluation{
		TotalConsumption: 10,
		NextStamina:      simulation.StaminaState{Level: 30},
	}
	got, err := nextStaminaForStep(
		simulation.StaminaState{Level: 40},
		&simulation.ManeuverState{Kind: simulation.ManeuverTack},
		transition,
		30*time.Minute,
		10,
		&simulation.StaminaRecoveryRules{PointsPerHour: 12},
	)
	if err != nil {
		t.Fatalf("calcul refusé: %v", err)
	}
	if math.Abs(float64(got.Level-36)) > 1e-12 {
		t.Errorf("stamina = %.3f, attendue 36 (40 - 10 + 6)", got.Level)
	}
}

func TestNextStaminaForStepBoundsTheManeuverBalance(t *testing.T) {
	for _, test := range []struct {
		name          string
		initial, cost simulation.StaminaLevel
		rules         *simulation.StaminaRecoveryRules
		next, want    simulation.StaminaLevel
	}{
		{"réserve épuisée", 4, 20, &simulation.StaminaRecoveryRules{PointsPerHour: 12}, 0, 0},
		{"réserve pleine", 100, 2, &simulation.StaminaRecoveryRules{PointsPerHour: 12}, 98, 100},
		{"récupération inconnue", 40, 10, nil, 30, 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := nextStaminaForStep(
				simulation.StaminaState{Level: test.initial},
				&simulation.ManeuverState{Kind: simulation.ManeuverTack},
				&simulation.TransitionEvaluation{TotalConsumption: test.cost, NextStamina: simulation.StaminaState{Level: test.next}},
				30*time.Minute, 10, test.rules,
			)
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(float64(got.Level-test.want)) > 1e-12 {
				t.Errorf("stamina = %.3f, attendue %.3f", got.Level, test.want)
			}
		})
	}
}

func TestNextStaminaForStepDoesNotRecoverUnknownManeuverCost(t *testing.T) {
	initial := simulation.StaminaState{Level: 40}
	got, err := nextStaminaForStep(
		initial,
		&simulation.ManeuverState{
			Kind:        simulation.ManeuverNone,
			SailChanged: true,
		},
		nil,
		30*time.Minute,
		10,
		&simulation.StaminaRecoveryRules{PointsPerHour: 12},
	)
	if err != nil {
		t.Fatalf("calcul refusé: %v", err)
	}
	if got != initial {
		t.Errorf("stamina = %+v, attendue %+v", got, initial)
	}
}

func TestNextStaminaForStepPreservesStateWhenManeuverIsUnknown(t *testing.T) {
	initial := simulation.StaminaState{Level: 40}
	got, err := nextStaminaForStep(
		initial,
		nil,
		nil,
		30*time.Minute,
		10,
		&simulation.StaminaRecoveryRules{PointsPerHour: 12},
	)
	if err != nil {
		t.Fatalf("calcul refusé: %v", err)
	}
	if got != initial {
		t.Errorf("stamina = %+v, attendue %+v", got, initial)
	}
}

func TestNextStaminaForStepRejectsInvalidRecovery(t *testing.T) {
	_, err := nextStaminaForStep(
		simulation.StaminaState{Level: 40},
		&simulation.ManeuverState{Kind: simulation.ManeuverNone},
		nil,
		-time.Minute,
		10,
		&simulation.StaminaRecoveryRules{PointsPerHour: 12},
	)
	if err == nil || !strings.Contains(err.Error(), "récupération") {
		t.Fatalf("erreur = %v, récupération invalide attendue", err)
	}
}
