import { formatLocalDateTime, parseLocalDate } from "./geo.ts";

/**
 * Heure de départ à utiliser pour le formulaire et le calcul. Tant qu'aucune
 * heure n'a été choisie, c'est l'heure actuelle. Une heure choisie est
 * conservée, sauf si elle est passée alors que le calcul part de la position
 * live du bateau.
 */
export function departureInstant(current: string, chosen: boolean, livePosition: boolean, now: Date): string {
  const present = formatLocalDateTime(now);
  if (!chosen || current.trim() === "") return present;
  if (!livePosition) return current;
  try {
    return Date.parse(parseLocalDate(current)) < Date.parse(parseLocalDate(present)) ? present : current;
  } catch {
    // Saisie incomplète : le calcul signalera la date invalide.
    return current;
  }
}
