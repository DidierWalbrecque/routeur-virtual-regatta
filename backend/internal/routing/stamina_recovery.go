package routing

import (
	"fmt"
	"time"

	"github.com/DidierWalbrecque/routeur-virtual-regatta/backend/internal/simulation"
)

func nextStaminaForStep(
	current simulation.StaminaState,
	maneuver *simulation.ManeuverState,
	transition *simulation.TransitionEvaluation,
	stepDuration time.Duration,
	windKnots float64,
	rules *simulation.StaminaRecoveryRules,
) (simulation.StaminaState, error) {
	if transition != nil {
		if transition.TotalConsumption > 0 {
			return staminaAfterManeuver(current, *transition, stepDuration, windKnots, rules)
		}
		current = transition.NextStamina
	}
	if maneuver == nil {
		return current, nil
	}
	if maneuver.Kind == simulation.ManeuverTack ||
		maneuver.Kind == simulation.ManeuverGybe ||
		maneuver.SailChanged {
		return current, nil
	}
	if rules == nil {
		return current, nil
	}

	recovered, err := current.RecoveredForWind(stepDuration, windKnots, *rules)
	if err != nil {
		return simulation.StaminaState{}, fmt.Errorf(
			"récupération de stamina du pas impossible: %w",
			err,
		)
	}
	return recovered, nil
}

// staminaAfterManeuver retire le coût d'une manœuvre et ajoute ce que le pas
// récupère. Le bilan n'est borné à [0, 100] qu'à la fin : une manœuvre plus
// coûteuse que la réserve laisse 0. Valeurs comparées à un export SERMAR du
// 24/11/2026 (100 → 86,3 pour un empannage par 2,1 nd, 98,6 → 83,6 pour un
// virement par 5,7 nd).
func staminaAfterManeuver(
	current simulation.StaminaState,
	transition simulation.TransitionEvaluation,
	stepDuration time.Duration,
	windKnots float64,
	rules *simulation.StaminaRecoveryRules,
) (simulation.StaminaState, error) {
	if rules == nil {
		return transition.NextStamina, nil
	}
	gained, err := simulation.StaminaState{}.RecoveredForWind(stepDuration, windKnots, *rules)
	if err != nil {
		return simulation.StaminaState{}, fmt.Errorf(
			"récupération de stamina du pas impossible: %w",
			err,
		)
	}
	level := current.Level - transition.TotalConsumption + gained.Level
	return simulation.StaminaState{Level: max(0, min(100, level))}, nil
}
