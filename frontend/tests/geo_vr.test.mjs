import assert from "node:assert/strict";
import test from "node:test";

import { cutContourAtBreaks, forwardContour, formatVirtualRegattaPosition, parseLocalDate, parseVirtualRegattaPosition, isochroneDisplayInterval, trimStalledContour } from "../src/lib/geo.ts";
import { checkpointFeatures, checkpointLabel, equipmentFromVrOptions, meaningfulName, usableCheckpoints } from "../src/lib/vr.ts";

test("parseVirtualRegattaPosition et formatVirtualRegattaPosition sont réciproques", () => {
  const position = parseVirtualRegattaPosition(`47°26'11.95"N - 24°54'55.32"W`);
  assert.ok(position);
  assert.ok(Math.abs(position.latitude - (47 + 26 / 60 + 11.95 / 3600)) < 1e-9);
  assert.ok(Math.abs(position.longitude - -(24 + 54 / 60 + 55.32 / 3600)) < 1e-9);
  assert.equal(formatVirtualRegattaPosition(position), `47°26'11.95"N - 24°54'55.32"W`);
  // L'ancien format reste accepté en entrée (rétro-compat).
  const legacy = parseVirtualRegattaPosition(`13°N 07'16" - 121°E 35'12"`);
  assert.ok(legacy);
  assert.ok(Math.abs(legacy.latitude - (13 + 7 / 60 + 16 / 3600)) < 1e-9);
  const west = parseVirtualRegattaPosition(`49°04'21.00"N - 4°02'46.00"W`);
  assert.ok(west && west.longitude < 0);
  assert.equal(formatVirtualRegattaPosition(west), `49°04'21.00"N - 4°02'46.00"W`);
  assert.equal(parseVirtualRegattaPosition("n'importe quoi"), null);
});

test("parseLocalDate refuse un format invalide", () => {
  assert.throws(() => parseLocalDate("2026-11-01"), /JJ\/MM\/AAAA/);
  assert.match(parseLocalDate("01/11/2026 12:30"), /^2026-11-0[12]T/);
});

test("equipmentFromVrOptions reconnaît les alias du jeu", () => {
  const owned = equipmentFromVrOptions(["Foil", "reach", "hull_polish", "WINCHES"]);
  assert.deepEqual([...owned].sort(), ["code0", "foils", "hull_polish", "pro_winches"]);
  assert.equal(equipmentFromVrOptions(undefined).size, 0);
});

test("les portes passées ou à terre ne sont pas utilisables", () => {
  const point = { latitude: 1, longitude: 2 };
  const state = {
    gateGroupCounters: [true, false, false],
    checkpoints: [
      { group: 1, id: 1, display: "buoy", start: point, end: point },
      { group: 2, id: 1, display: "buoy", start: point, end: point },
      { group: 3, id: 1, display: "buoy", start: point, end: point, onLand: true },
    ],
  };
  assert.deepEqual(usableCheckpoints(state).map((checkpoint) => checkpoint.group), [2]);
  const features = checkpointFeatures(state);
  // Une seule porte utilisable : un point, sur sa marque de départ.
  assert.equal(features.length, 1);
  assert.equal(features[0].geometry.type, "Point");
});

test("une porte nommée « none » par le jeu affiche son sens de passage", () => {
  const point = { latitude: 1, longitude: 2 };
  assert.equal(checkpointLabel({ group: 4, id: 4, name: "none", side: "port", start: point, end: point }, 0), "P4.4 — bâbord");
  assert.equal(checkpointLabel({ group: 4, id: 5, name: " None ", display: "", start: point, end: point }, 1), "P4.5 — sens libre");
  assert.equal(checkpointLabel({ group: 1, id: 1, name: "none", display: "Bouée de Marie-Galante", start: point, end: point }, 0), "P1.1 — Bouée de Marie-Galante");
  assert.equal(checkpointLabel({ group: 2, id: 1, name: "Cap Horn", rhumb: true, start: point, end: point }, 0), "P2.1 — Cap Horn");

  // Le jeu ne montre pas les portes « none » : la carte non plus.
  assert.deepEqual(checkpointFeatures({ checkpoints: [{ group: 4, id: 4, name: "Cap", display: "none", side: "stbd", start: point, end: point }] }), []);
  const [label] = checkpointFeatures({ checkpoints: [{ group: 4, id: 4, name: "buoy", display: "buoy", side: "stbd", start: point, end: point }] });
  assert.equal(label.properties.name, "tribord");
  assert.equal(label.properties.label, "P4.4 — tribord");

  assert.equal(meaningfulName("none"), null);
  assert.equal(meaningfulName("buoy"), null);
  assert.equal(checkpointLabel({ group: 2, id: 2, name: "buoy", side: "stbd", start: point, end: point }, 0), "P2.2 — tribord");
  assert.equal(meaningfulName(undefined), null);
  assert.equal(meaningfulName(" Pointe-à-Pitre "), "Pointe-à-Pitre");
});

test("forwardContour garde l'arc tourné vers la destination", () => {
  const ring = [
    { latitude: 0, longitude: 0 },
    { latitude: 1, longitude: 1 },
    { latitude: 0, longitude: 2 },
    { latitude: -1, longitude: 1 },
  ];
  assert.deepEqual(forwardContour(ring, { x: 0, y: 0 }), []);
  assert.ok(forwardContour(ring, { x: 1, y: 0 }).length >= 2);
});

test("cutContourAtBreaks ne coupe que les côtés signalés, même longs", () => {
  const ring = [
    { latitude: 0, longitude: 0 },
    { latitude: 0, longitude: 0.01 },
    // Côté de 30 milles : au près, c'est un vrai bord du front.
    { latitude: 0, longitude: 0.51 },
    { latitude: 0, longitude: 0.52 },
    { latitude: 0, longitude: 0.53 },
  ];
  assert.deepEqual(cutContourAtBreaks(ring, ring, []).map((part) => part.length), [5]);
  // Le côté 2 -> 3 traverse une île : il est coupé, dans un sens comme dans l'autre.
  assert.deepEqual(cutContourAtBreaks(ring, ring, [2]).map((part) => part.length), [3, 2]);
  assert.deepEqual(cutContourAtBreaks([...ring].reverse(), ring, [2]).map((part) => part.length), [2, 3]);
});

test("forwardContour garde les flancs de l'enveloppe quand l'angle s'élargit", () => {
  // Carré orienté nord-sud ; la destination est plein sud.
  const square = [
    { latitude: 0, longitude: 0 },
    { latitude: 0, longitude: 1 },
    { latitude: 1, longitude: 1 },
    { latitude: 1, longitude: 0 },
    { latitude: 0, longitude: 0 },
  ];
  const south = { x: 0, y: -1 };
  // À 90°, seul le côté sud reste : les flancs est et ouest disparaissent.
  assert.equal(forwardContour(square, south).length, 2);
  // À 110°, les flancs, perpendiculaires à la direction, sont gardés.
  assert.equal(forwardContour(square, south, 110).length, 4);
  // Le côté nord, tourné à l'opposé, n'est jamais tracé.
  assert.ok(forwardContour(square, south, 179).length < 5);
});

import { EQUIPMENT, EQUIPMENT_LABELS } from "../src/lib/vr.ts";

test("chaque équipement a un libellé lisible", () => {
  for (const item of EQUIPMENT) {
    assert.ok(EQUIPMENT_LABELS[item], `libellé manquant pour ${item}`);
    assert.ok(!EQUIPMENT_LABELS[item].includes("_"), `libellé technique pour ${item}`);
  }
});

test("trimStalledContour retire les côtés où le front n'a pas avancé", () => {
  // Front précédent : ligne le long de l'équateur, de 0° à 1°E.
  const previous = [
    { latitude: 0, longitude: 0 },
    { latitude: 0, longitude: 1 },
  ];
  // Nouveau front : la moitié ouest reste collée au précédent (bloquée par une
  // côte), la moitié est a avancé de 0,2° (12 milles).
  const part = [
    { latitude: 0, longitude: 0 },
    { latitude: 0.001, longitude: 0.2 },
    { latitude: 0.001, longitude: 0.4 },
    { latitude: 0.2, longitude: 0.6 },
    { latitude: 0.2, longitude: 0.8 },
    { latitude: 0.2, longitude: 1 },
  ];
  const parts = trimStalledContour([part], previous);
  assert.equal(parts.length, 1);
  // La partie bloquée disparaît : le tracé commence sur le côté de transition
  // (redécoupé en petits morceaux) et finit au bout du front.
  const first = parts[0][0];
  assert.ok(first.longitude > 0.4 && first.longitude < 0.6, `début ${first.longitude}`);
  assert.deepEqual(parts[0].at(-1), part.at(-1));
  // Un front qui avance partout est gardé en entier.
  const advanced = part.map((point) => ({ latitude: point.latitude + 0.3, longitude: point.longitude }));
  const kept = trimStalledContour([advanced], previous);
  assert.equal(kept.length, 1);
  assert.deepEqual([kept[0][0], kept[0].at(-1)], [advanced[0], advanced.at(-1)]);
  // Sans front précédent, rien n'est retiré.
  assert.deepEqual(trimStalledContour([part], []), [part]);
});

test("trimStalledContour retire le milieu d'un long côté collé au front précédent", () => {
  const previous = [
    { latitude: 0, longitude: 0 },
    { latitude: 0, longitude: 2 },
  ];
  // Deux pointes qui avancent, reliées par un long côté resté sur le front précédent.
  const part = [
    { latitude: 0.3, longitude: 0 },
    { latitude: 0.001, longitude: 0.1 },
    { latitude: 0.001, longitude: 1.9 },
    { latitude: 0.3, longitude: 2 },
  ];
  const parts = trimStalledContour([part], previous);
  assert.equal(parts.length, 2);
  assert.ok(parts.every((piece) => piece.every((point) => point.longitude < 0.3 || point.longitude > 1.7)));
});

test("isochroneDisplayInterval espace les isochrones selon le zoom", () => {
  // Front à 0,3 mille/min (18 nœuds), pas de 10 min.
  // Zoomé (20 px/mille) : 10 min = 60 px, tout est affiché.
  assert.equal(isochroneDisplayInterval(10, 0.3, 20), 10);
  // Dézoomé (0,5 px/mille) : 10 min = 1,5 px ; 1 h = 9 px ; 2 h = 18 px.
  assert.equal(isochroneDisplayInterval(10, 0.3, 0.5), 120);
  // L'intervalle reste un multiple du pas de calcul.
  assert.equal(isochroneDisplayInterval(15, 0.3, 2), 30);
  // Vitesse inconnue : on garde le pas.
  assert.equal(isochroneDisplayInterval(10, 0, 0.5), 10);
});

test("minZoomForWidth garde le monde au moins aussi large que la carte", async () => {
  const { minZoomForWidth } = await import("../src/lib/geo.ts");
  // 512 px de monde au zoom 0 : 2312 px de carte demandent un zoom ≥ log2(2312/512) ≈ 2,18.
  assert.ok(Math.abs(minZoomForWidth(2312) - Math.log2(2312 / 512)) < 1e-12);
  assert.ok(512 * 2 ** minZoomForWidth(2312) >= 2312 - 1e-9);
  // Petit écran : jamais sous le zoom 1 ; largeur inconnue : zoom 1.
  assert.equal(minZoomForWidth(400), 1);
  assert.equal(minZoomForWidth(0), 1);
});
