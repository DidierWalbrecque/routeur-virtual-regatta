import assert from "node:assert/strict";
import test from "node:test";
import { departureInstant } from "../src/lib/departure_time.ts";

const now = new Date(2026, 11, 14, 15, 30, 45);

test("sans choix, l'heure de départ suit l'heure actuelle", () => {
  assert.equal(departureInstant("14/12/2026 09:00", false, false, now), "14/12/2026 15:30");
});

test("une heure future choisie est conservée", () => {
  assert.equal(departureInstant("15/12/2026 06:00", true, true, now), "15/12/2026 06:00");
});

test("une heure choisie puis dépassée est remplacée depuis la position live seulement", () => {
  assert.equal(departureInstant("14/12/2026 09:00", true, true, now), "14/12/2026 15:30");
  assert.equal(departureInstant("14/12/2026 09:00", true, false, now), "14/12/2026 09:00");
});

test("une saisie invalide est laissée au calcul, un champ vide reprend l'heure actuelle", () => {
  assert.equal(departureInstant("14/12", true, true, now), "14/12");
  assert.equal(departureInstant("", true, true, now), "14/12/2026 15:30");
});
