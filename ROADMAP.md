# Roadmap de développement — skulldo

> **But :** ordre chronologique des tâches de développement, **sans estimation de durée**.
> **Références :** [README.md](README.md) · [documentation/spec_archi.md](documentation/spec_archi.md) · [documentation/spec_tests.md](documentation/spec_tests.md) · [documentation/ops.md](documentation/ops.md)
> **Légende :** `[x]` fait · `[ ]` à faire. Chaque phase se termine par un **gate** à valider avant de passer à la suivante.

## État actuel

- [x] Documentation v1 complète : specs, README, CONTRIBUTING, `ops.md`.
- [ ] **Phase 0 — Bootstrap** : branche `chore/bootstrap` en cours (`go.mod`, squelette, `internal/version`, `.gitignore`, `.env.example`, CI minimale, `CHANGELOG.md`) ; reste lint, `govulncheck`, script de couverture et merge.
- [ ] **Phase 1 — Moteur Go**
- [ ] **Phase 2 — Persistance SQLite et email**
- [ ] **Phase 3 — Protocole, vues, lobby, session, serveur**
- [ ] **Phase 4 — Client Godot (Android d'abord)**
- [ ] **Phase 5 — Design/UX et assets**
- [ ] **Phase 6 — Packaging Android, release et mise en production**
- [ ] **Phase 7 — Backlog post-v1**

---

## Phase 0 — Finaliser le bootstrap (`chore/bootstrap`)

- [ ] Relire et committer les fichiers de bootstrap sur `chore/bootstrap`.
- [ ] Vérifier la CI minimale : `gofmt`, `go vet`, `go test ./... -race -coverprofile`, `go build`.
- [ ] Ajouter `.golangci.yml` et l'étape `golangci-lint` en CI (aligné sur `spec_tests.md` §7.2).
- [ ] Ajouter `govulncheck` en CI.
- [ ] Ajouter `scripts/check-coverage.sh` (seuils par couche, gère les paquets présents) et le brancher en CI.
- [ ] Compléter `CHANGELOG.md` `[Unreleased]` si besoin.
- [ ] Fusionner `chore/bootstrap` dans `main` après CI verte.

**Gate :** CI verte sur `main`, module Go initialisé, squelette serveur démarrable, aucun secret commité.

---

## Phase 1 — Moteur Go (`feat/engine-*`)

Branche suggérée : `feat/engine-core` puis `test/engine-properties` (ou une branche unique si le périmètre reste maîtrisé).

### 1.1 Modèle et types

- [ ] Créer `internal/engine/skull.go` : `Game`, `Player`, `Disc`, `PlayerID`, `RulesConfig`, validation des règles fixes (`challenges_to_win = 2`, `lone_skull_elimination = true`, `double_elimination_first_player = next_after_challenger`).
- [ ] Définir les erreurs typées : action illégale, acteur non attendu, arguments invalides.
- [ ] Définir les états et sous-états (`states.go`) : `ROUND_PREP`, `PLACE_OR_CHALLENGE`, `BIDDING`, `REVEAL_OWN`, `REVEAL_OTHERS`, `PENALTY`, `LAST_CHANCE_OFFER`, `DESIGNATE_FIRST_PLAYER`, `GAME_END`, avec les données associées (bidding, challenger/target, revealed, penalty, last chance).
- [ ] Définir les événements (`events.go`) correspondant au catalogue de `spec_protocole.md` §8.2.
- [ ] Injecter une source aléatoire (premier joueur, mélange) pour des tests déterministes.

### 1.2 Transitions et actions

- [ ] Implémenter `ROUND_PREP` : pose initiale simultanée, pose unique par joueur, passage à `PLACE_OR_CHALLENGE`.
- [ ] Implémenter `PLACE_OR_CHALLENGE` : `PlaceDisc`, `StartChallenge`, main vide → `StartChallenge` obligatoire, joueur suivant, arrêt de la phase de pose.
- [ ] Implémenter `BIDDING` : `Bid`, `Pass`, fin par enchère max ou extinction, jamais de Challenger manquant, `passed` définitif.
- [ ] Implémenter `REVEAL_OWN` : ordre sommet→base, arrêt à `target`, épuisement de la pile → `REVEAL_OTHERS`.
- [ ] Implémenter `REVEAL_OTHERS` : choix libre d'un adversaire avec disque caché, assertion défensive d'épuisement impossible.
- [ ] Implémenter `PENALTY` 4.7a (crâne adverse, choix aveugle par le propriétaire), 4.7b (crâne propre, choix éclairé), 4.7c (vérifications d'élimination, premier joueur suivant), 4.7d.
- [ ] Implémenter `LAST_CHANCE_OFFER` : `TakeLastChance`, `RefuseLastChance`, statut `available`/`in_use`/`consumed`, retour en main normal.
- [ ] Implémenter `DESIGNATE_FIRST_PLAYER`.
- [ ] Implémenter `ROUND_END` : récupération des disques, vérifications de victoire, premier joueur suivant, manche suivante.
- [ ] Implémenter `GAME_END` : état terminal, `winner` et `end_reason`.
- [ ] Implémenter l'action transverse `Forfeit` (`spec_moteur.md` §4.12) : élimination immédiate, retrait main + pile + tas rassemblé en `PENALTY`, manche continue ou `RoundEnded` `aborted`, pari impossible, `next_after_challenger`, dernier survivant, acteur déjà éliminé.
- [ ] Implémenter la génération des `expected_actors` et des actions légales par état/acteur (bornes `n`, `k`, cibles, index, enum de disques).
- [ ] Vérifier les cas limites : crâne solitaire, double élimination, ordre de résolution, `ROUND_END` après `Forfeit`.

### 1.3 Tests et invariants

- [ ] Tests table-driven par état/action : actions légales, illégales, acteur non attendu, arguments invalides, rejet **sans mutation**.
- [ ] Un test dédié par invariant `spec_moteur.md` §7 (1 à 11), nommés selon `spec_tests.md` §5.
- [ ] Tests de propriétés `rapid` : `TestEngine_InvariantsHold`, `TestEngine_IllegalActionDoesNotMutate`, `TestEngine_Terminates`, `TestEngine_EventsSequence`, *stateful testing*.
- [ ] Fuzzing `FuzzEngineActionSequence` + seed corpus dans `testdata/fuzz/`.
- [ ] Vérifier que `engine` n'importe que la stdlib et ne dépend ni du temps ni du réseau.
- [ ] Atteindre le seuil de couverture moteur ≥ 95 % (invariants couverts à 100 %).

**Gate :** `go test ./internal/engine/... -race` vert, propriétés et fuzzing passent, couverture ≥ 95 %, `go vet`/lint verts.

---

## Phase 2 — Persistance SQLite et email (`feat/store-*`, `feat/mail-*`)

### 2.1 Base et migrations

- [ ] Ajouter les dépendances `modernc.org/sqlite` et `golang.org/x/crypto/argon2` (`go get`, `go mod tidy`).
- [ ] Créer `internal/store` : ouverture DB, DSN/pragmas (`WAL`, `foreign_keys`, `busy_timeout`), pool, permissions `0600`.
- [ ] Mettre en place les migrations embarquées (`embed.FS`), `schema_migrations`, application transactionnelle au démarrage, échec bloquant.
- [ ] Écrire la migration `0001_init.sql` : `accounts`, `sessions`, `password_reset_tokens`, index.

### 2.2 Comptes, jetons, réinitialisation

- [ ] Implémenter les comptes : création transactionnelle, unicité pseudo/email, normalisation, hash Argon2id PHC, vérification, login par pseudo ou email, mapping des erreurs (`USERNAME_TAKEN`, `EMAIL_TAKEN`, `INVALID_CREDENTIALS`).
- [ ] Implémenter les sessions : génération 32 octets `base64url`, stockage SHA-256, validation + expiration glissante 30 jours, `logout` (jeton courant), révocation de toutes les sessions, nettoyage périodique.
- [ ] Implémenter les jetons de réinitialisation : demande (révocation des précédents), validation 1 h, usage unique, transaction de reset (mot de passe + révocation sessions + autres jetons).
- [ ] Implémenter `internal/mail` : envoi SMTP direct configurable (host/port/TLS/from/timeout), email de réinitialisation, gestion d'erreur sans crash.
- [ ] Ajouter la configuration typée (package dédié ou `internal/config`) : lecture `SKULLDO_*`, valeurs par défaut, validation fail-fast (aligné sur `ops.md` §2.1).

### 2.3 Tests persistance/email

- [ ] Tests avec base SQLite réelle dans `t.TempDir()` et migrations appliquées.
- [ ] Tests unicité/concurrence (deux inscriptions simultanées, deux resets concurrents), persistance après réouverture.
- [ ] Tests avec horloge injectée pour l'expiration glissante et les jetons de reset.
- [ ] Faux serveur SMTP local : contenu de l'email, absence de mot de passe, échec SMTP.
- [ ] Tests de requêtes paramétrées (pseudo/email avec caractères SQL).
- [ ] Atteindre le seuil de couverture `store`/`mail` ≥ 85 %.

**Gate :** tests `store`/`mail` verts avec `-race`, couverture ≥ 85 %, migrations idempotentes, aucune donnée en clair.

---

## Phase 3 — Protocole, vues, lobby, session et serveur (`feat/protocol-*`, `feat/server-*`)

### 3.1 Protocole (`internal/protocol`)

- [ ] Définir toutes les enveloppes client → serveur : `hello`, `register`, `login`, `logout`, `request_password_reset`, `reset_password`, `create_room`, `join_room`, `leave_room`, `update_room`, `kick_player`, `start_game`, `action`, `forfeit`, `ping`, `pong`.
- [ ] Définir toutes les enveloppes serveur → client : `welcome`, `session`, `password_reset_requested`, `password_reset`, `room`, `room_left`, `view`, `event`, `error`, `ping`, `pong`.
- [ ] Implémenter la sérialisation/désérialisation JSON, champs inconnus, validation des arguments, codes d'erreur, corrélation `id`, version `protocol: 1`.
- [ ] Implémenter le catalogue d'événements et les séquences de `spec_protocole.md` §8.3.
- [ ] Tests aller-retour pour chaque message, erreurs, exemples JSON de la spec, compatibilité ascendante.
- [ ] Golden files pour les messages/vues/événements de référence.

### 3.2 Vues filtrées (`internal/view`)

- [ ] Construire `GameView` : `state`, `round_number`, `first_player`, `expected_actors`, `winner`, `end_reason`, `players`, `table`, `self`.
- [ ] Implémenter les sections par état (`bidding`, `reveal`, `penalty`, `last_chance`), `legal_actions` structurées, compteurs, `revealed`.
- [ ] Implémenter les règles de visibilité : `self.hand` selon l'état (dont `PENALTY` propre/adverse), piles jamais exposées, `DiscDiscarded.disc` uniquement au Challenger.
- [ ] Tests de filtrage par état/joueur, tests de non-fuite d'information cachée, golden tests.

### 3.3 Lobby (`internal/lobby`)

- [ ] Implémenter le modèle de room : code à 6 caractères, hôte, sièges, règles effectives, présence.
- [ ] Implémenter `create_room`, `join_room`, `leave_room`, `kick_player`, `update_room` (fusion partielle `RulesConfig`, clés inconnues rejetées), transfert d'hôte, renumérotation des `id`.
- [ ] Implémenter les conditions de `start_game` (hôte, 3–6 joueurs, tous connectés, `first_player` optionnel).
- [ ] Tests des opérations lobby, des erreurs (`ROOM_*`, `NOT_HOST`, `INVALID_RULES`, `PLAYERS_DISCONNECTED`, `SERVER_BUSY`), couverture ≥ 85 %.

### 3.4 Session (`internal/session`)

- [ ] Implémenter l'acteur de room : boîte aux lettres unique, registre global, sérialisation des opérations, `seq` monotone.
- [ ] Implémenter le traitement des actions/forfait : validation, appel moteur, diffusion événements puis vues, `GAME_END` → `LOBBY`, rematch.
- [ ] Implémenter présence/déconnexion : `connected`, délai de grâce 60 s, `disconnect_epoch`, suspension/reprise des timers, TTL non-éliminés en `IN_GAME` / membres en `LOBBY`, `room_closed`.
- [ ] Implémenter les actions par défaut d'un acteur attendu éliminé (`DesignateFirstPlayer` suivant, `PickDiscToDiscard(0)`).
- [ ] Implémenter la révocation `reset_password` : fermeture des autres WS `4003`, détachement de la room, grâce.
- [ ] Implémenter l'arrêt propre (drain 5 s, `1001`, timers annulés), limites (`max_rooms`, rate limiting, heartbeat, taille message).
- [ ] Tests session avec horloge manuelle, concurrence, `-race`, couverture ≥ 85 %.

### 3.5 Serveur et câblage (`cmd/skulldo-server`, `internal/config`)

- [ ] Charger et valider toute la configuration d'environnement au démarrage (fail-fast, valeurs par défaut de `ops.md` §2.2).
- [ ] Logger JSON `slog` conforme à `ops.md` §3.2 (niveau, composants, champs, aucune donnée sensible).
- [ ] Choisir la bibliothèque WebSocket Go et implémenter `/ws` : frames texte, taille max 16 Kio, heartbeat, codes de fermeture, backpressure.
- [ ] Implémenter les handlers comptes/lobby/action/forfait, la resynchronisation `room` + `view`, les erreurs + `view` courante.
- [ ] Implémenter les endpoints d'administration : `/healthz`, `/readyz` (DB + migrations), `/version`, `/metrics` Prometheus (métriques `skulldo_*`).
- [ ] Câbler `engine` + `store` + `mail` + `lobby` + `session` + `view` + `protocol`.
- [ ] Arrêt propre sur `SIGINT`/`SIGTERM` et fermeture `1001`.
- [ ] Ajouter `Dockerfile` multi-stage (binaire statique, non-root, ports 8080/9090, `ldflags` version/commit).

### 3.6 Tests d'intégration et CI

- [ ] Créer `internal/testutil` : horloge manuelle, faux SMTP, client WebSocket, exécuteur de scénarios, helpers golden.
- [ ] Implémenter les scénarios E2E 1 à 13 de `spec_tests.md` §4.6 (auth, reset, room, partie complète, reconnexion, grâce/forfait, TTL, arrêt/redémarrage, non-fuite, reset en room, TTL avec spectateur).
- [ ] Étendre la CI : seuils de couverture par couche (moteur, protocole/vues, lobby, session, store/mail), smoke fuzzing, build Docker.
- [ ] Recette manuelle : deux clients WebSocket jouent une manche complète contre le serveur.

**Gate :** E2E 1–13 verts, `go test ./... -race` vert, seuils de couverture respectés, CI complète verte, serveur démarrable et jouable via `/ws`.

---

## Phase 4 — Client Godot (`feat/client-*`)

Cible : **mobile Android en paysage en priorité**, exécutable en fenêtre sur desktop pour le développement.

### 4.1 Socle Godot

- [ ] Créer le projet `client/` (Godot 4.8), orientation paysage, résolution de référence, zones sûres, input tactile/souris.
- [ ] Implémenter `core/protocol.gd`, `core/error_codes.gd`, `core/reconnect_policy.gd`, `core/token_store.gd`, `core/event_queue.gd`.
- [ ] Créer les autoloads `NetClient`, `App`, `GameStore`.
- [ ] Installer GUT, structure `tests/unit` / `tests/integration`, commande headless.

### 4.2 Réseau, comptes et jeton

- [ ] Implémenter `WebSocketPeer` : connexion, lecture/écriture JSON, heartbeat `ping`/`pong`, backoff, codes de fermeture (`4002`, `4003`, `4001`, `1001`, `1000`).
- [ ] Implémenter l'envoi d'action unique en vol (`pending_action_id`), attente de `view`/`error`, pas de mutation optimiste.
- [ ] Implémenter les écrans `Login`, `Register`, `ResetRequest`, `ResetConfirm` et la gestion `session`/`welcome`.
- [ ] Implémenter `TokenStore` desktop fallback (`user://session.cfg`) pour le développement.
- [ ] **Spike Android keystore** : export Android Godot 4.8, plugin/GDExtension minimal `save`/`load`/`clear` avec Android Keystore, persistance après redémarrage/mise à jour, décision plugin maison vs tiers, amendement de `spec_client_godot.md` §4.2/§11.

### 4.3 Lobby et salle d'attente

- [ ] `LobbyScreen` : création de room (règles configurables `last_chance_disc`), rejoindre par code, gestion des erreurs.
- [ ] `RoomScreen` : code, joueurs, présence, hôte, règles, contrôles hôte (`update_room`, `kick_player`, `start_game`), `leave_room`, gestion `room_left`/`room_closed`.

### 4.4 Plateau et actions

- [ ] Composants `PlayerPanel`, `MatView`, `DiscView`, `HandView`, `ActionBar`, dialogues de défi/enchère, sélecteurs de cible/défausse.
- [ ] `GameScreen` : rendu complet de la `view`, attente des acteurs, main personnelle uniquement, piles secrètes, pénalité (positions/index vs types rassemblés).
- [ ] `ActionBar` générée exclusivement depuis `self.legal_actions` (`enum`, `min`/`max`, `{}`), aucune action en dur.
- [ ] Écran de résultats : `winner`, `end_reason`, `challenges_won`, éliminés ; retour salle d'attente.
- [ ] Bouton `forfeit` avec confirmation, mode spectateur après forfait.

### 4.5 Reconnexion et résilience

- [ ] Overlay/bannière de reconnexion, backoff, annulation de l'action en attente, vidage de la file d'événements au resync.
- [ ] Gestion reprise mobile/arrière-plan, `welcome` + `room` + `view`, aucun rejeu d'événements.
- [ ] Tests GUT unitaires et d'intégration de scènes avec `NetClient` factice.

### 4.6 Juice et ergonomie

- [ ] Mapping `event` → animations/sons (table de `spec_client_godot.md` §6), file ordonnée.
- [ ] Option animations réduites et sons coupés, accessibilité de base, thème/asset (avec la spec design/UX).
- [ ] Recette manuelle deux clients (desktop et Android) sur une partie complète.

**Gate :** deux clients Godot jouent une partie complète via le serveur, reconnexion et forfait fonctionnent, GUT vert, build Android interne disponible.

---

## Phase 5 — Design/UX, thème et assets (peut précéder ou accompagner la fin de la Phase 4)

- [ ] Rédiger `documentation/spec_ux_design.md` : flux d'écrans, wireframes/maquettes, thème, palette, typographie, icônes, composants, sons, accessibilité, clés i18n (FR v1, structure EN prête).
- [ ] Produire les assets et le thème Godot (`ui/theme.tres`, icônes, illustrations, sons).
- [ ] Intégrer le thème et les assets dans les scènes.
- [ ] Vérifier lisibilité mobile paysage, zones sûres, cibles tactiles, contrastes.
- [ ] Compléter la recette visuelle/accessibilité.

---

## Phase 6 — Packaging Android, release et mise en production (`chore/release-*`, `chore/ops-*`)

### 6.1 Documentation légale et release

- [ ] Rédiger `documentation/spec_packaging_android.md` : signature, exports, versionnage, publication Play Store, permissions, tests appareils.
- [ ] Rédiger `PRIVACY.md` (données comptes/emails/jetons/logs, rétention, droits).
- [ ] Rédiger `CREDITS.md` et clarifier `LICENSE.md` (droits *Skull* : Hervé Marly, Thomas Vuarchex, Space Cowboys ; licence du code).
- [ ] Mettre en place le processus de release (`CHANGELOG.md`, tags `vX.Y.Z`, notes de version).

### 6.2 Android

- [ ] Créer le keystore de signature de l'application (distinct du keystore de session) et sécuriser les secrets de signature.
- [ ] Configurer les presets d'export Android, builds debug/release, tests sur appareil/émulateur.
- [ ] Ajouter le build Android à la CI (ou workflow dédié) et publier une version interne de test.
- [ ] Préparer la fiche Play Store (description, captures, politique de confidentialité, classification).

### 6.3 Serveur et exploitation

- [ ] Finaliser `Dockerfile` et `compose.yaml` (ports loopback, volume `/data`, `stop_grace_period`, healthcheck, logging borné).
- [ ] Ajouter le job CI build/push image GHCR (`sha-<short>`, tags de release, 2 dernières versions conservées).
- [ ] Configurer le VPS : `/opt/skulldo` (`.env` prod avec `0.0.0.0` dans le conteneur, `data/`, `backups/`, `scripts/backup.sh`).
- [ ] Configurer Caddy : site `skulldo.<domaine>`, proxy `/ws` vers `127.0.0.1:8080`, TLS automatique, refus des autres chemins.
- [ ] Configurer SigNoz/OTel Collector : scrape `/metrics`, collecte des logs JSON stdout, dashboards, alertes (aligné `ops.md` §3.5).
- [ ] Mettre en place la sauvegarde quotidienne 03:30 UTC, la rétention 7 quotidiens + 4 hebdomadaires, le contrôle d'intégrité et tester une restauration complète.
- [ ] Configurer SMTP LWS, SPF/DKIM/DMARC, tester un email de réinitialisation réel.
- [ ] Dérouler la checklist de première mise en production (`ops.md` §7) et faire un smoke test complet.
- [ ] Tagger la première release `v0.1.0`, publier l'image et le changelog.

**Gate :** serveur déployé sur le VPS, `/readyz` et métriques/logs visibles dans SigNoz, sauvegarde/restauration testées, build Android interne disponible, partie de bout en bout validée.

---

## Phase 7 — Backlog post-v1 (non ordonné)

- [ ] Sauvegarde hors site chiffrée (restic/S3/Backblaze).
- [ ] Traces OpenTelemetry vers SigNoz.
- [ ] Environnement de staging.
- [ ] Vérification d'email (`email_verified_at` + flux).
- [ ] Changement d'email/pseudo, suppression de compte/RGPD.
- [ ] OAuth / autres fournisseurs d'identité.
- [ ] Historique de parties et statistiques.
- [ ] Spectateurs, replays, bots/IA.
- [ ] Version iOS du client (Keychain).
- [ ] Multi-instance / PostgreSQL / routage sticky.
- [ ] Supervision externe (uptime/dead-man's switch).
- [ ] Optimisations et tests de charge.

---

## Règles transverses (à chaque tâche)

- [ ] La spec concernée est à jour si une décision change.
- [ ] Tests ajoutés (unitaires + intégration/E2E si contrat), `go test ./... -race` vert.
- [ ] Seuils de couverture respectés (`spec_tests.md` §7.1).
- [ ] `CHANGELOG.md` mis à jour dans `[Unreleased]` pour les changements notables.
- [ ] Aucun secret, aucune donnée personnelle ni jeton dans les logs/commits.
- [ ] Pas de `time.Sleep` dans les tests ; horloge/RNG injectés.
- [ ] CI verte (formatage, vet, lint, tests, build).
