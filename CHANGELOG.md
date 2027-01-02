# Changelog

Tous les changements notables de skulldo sont documentés dans ce fichier.

Le format s'inspire de [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/)
et le projet suit le [Semantic Versioning](https://semver.org/lang/fr/).

## [Unreleased]

### Added

- Initialisation du module Go `github.com/slythom/skulldo` (`go 1.27.5`).
- Arborescence `cmd/skulldo-server` et paquets `internal/` (`engine`, `protocol`, `view`, `lobby`, `session`, `store`, `mail`, `version`).
- Squelette du serveur : écoute jeu `/ws` (réponse `501` en attendant le protocole), écoute d'administration `/healthz` et `/version`, logs JSON `slog`, arrêt propre sur `SIGINT`/`SIGTERM`.
- Package `internal/version` pour la version et le commit de build.
- `.gitignore`, `.env.example` et workflow CI GitHub Actions (formatage, `go vet`, tests `-race` avec couverture en artefact, build).
- Configuration `golangci-lint`, scan de vulnérabilités `govulncheck` et script `scripts/check-coverage.sh` (seuils par couche) intégrés à la CI.
- Moteur de jeu pur `internal/engine` : modèle, états, actions, événements, transitions complètes (pose, enchères, révélations, pénalité, dernière chance, désignation), forfait transverse, cas limites (crâne solitaire, double élimination, `draw`).
- Tests du moteur : tests unitaires et table-driven, un test par invariant, propriétés `rapid` (invariants, non-mutation, terminaison, séquence d'événements, modèle stateful), fuzzing `FuzzEngineActionSequence` avec corpus, couverture ≥ 95 %.
- Spécifications mises à jour pour le cas `draw` (élimination simultanée de tous les survivants) et le dernier survivant en attente de `LAST_CHANCE_OFFER`.
- Socle de persistance SQLite `internal/store` : ouverture `modernc.org/sqlite` avec pragmas WAL/foreign_keys/busy_timeout, pool configurable, fichier et dossier aux permissions restrictives (`0600`/`0700`), migrations embarquées transactionnelles (`embed.FS`, `schema_migrations`) et migration initiale `0001_init.sql` (`accounts`, `sessions`, `password_reset_tokens`, index).
- Tests du socle SQLite : pragmas, permissions, chemin par défaut, contraintes/`ON DELETE CASCADE`, persistance après réouverture, rollback des migrations en échec, versions inconnues et couverture `store` ≥ 85 %.
- Comptes et authentification dans `internal/store` : validation/normalisation pseudo, email et mot de passe, hachage Argon2id au format PHC, inscription transactionnelle, login par pseudo ou email, erreurs typées (`USERNAME_TAKEN`, `EMAIL_TAKEN`, `INVALID_CREDENTIALS`).
- Sessions et réinitialisation dans `internal/store` : jetons opaques 256 bits stockés en SHA-256, expiration glissante 30 jours, `logout`, révocation globale, nettoyage des lignes anciennes, jetons de réinitialisation à usage unique valables 1 h, révocation des jetons précédents et transaction de reset.
- Configuration de persistance injectable : horloge, source aléatoire, paramètres Argon2id, TTL de session et de réinitialisation ; tests de concurrence, d'expiration, de persistance après réouverture et de requêtes paramétrées.
- Envoi SMTP direct `internal/mail` : modes `none`, `starttls` et `tls`, authentification `PLAIN`, timeout/contexte, email de réinitialisation avec lien optionnel `public_reset_url`, erreurs sans fuite de secrets.
- Configuration typée `internal/config` : lecture des variables `SKULLDO_*`, valeurs par défaut de `ops.md`, validation fail-fast (adresses, durées, limites, Argon2, SMTP, rate limits).
- Tests SMTP et configuration : faux serveur SMTP local (plain, STARTTLS, TLS implicite, auth, échecs), validation des défauts/overrides/erreurs de configuration, couverture `mail` ≥ 85 %.
- Protocole réseau `internal/protocol` : enveloppes client/serveur, sérialisation/désérialisation JSON stricte, validation des arguments d’action et des règles partielles, corrélation `id`, catalogue d’événements et codes d’erreur, vues et messages de room.
- Tests protocole : aller-retour de tous les messages/événements, erreurs de décodage, exemples JSON de `spec_protocole.md`, compatibilité ascendante, golden files et fuzzing `FuzzProtocolDecode` avec corpus, couverture ≥ 85 %.
- Vues filtrées `internal/view` : construction des `protocol.View` depuis `engine.Game` (compteurs, table par état, `self.hand`, `legal_actions` structurées), filtrage des événements avec `DiscDiscarded.disc` privé au Challenger.
- Tests de vues : tous les états, actions légales, visibilité/main selon `PENALTY`, non-fuite d’information cachée, golden files et couverture ≥ 85 %.
- Lobby `internal/lobby` : modèle de room et gestionnaire, codes à 6 caractères avec alphabet sans ambiguïté, unicité/collisions, limite `max_rooms`, création/join/leave/kick/update, renumérotation des sièges, transfert d’hôte, règles partielles et conditions de `start_game`.
- Tests lobby : codes et collisions, erreurs (`ROOM_*`, `NOT_HOST`, `INVALID_RULES`, `PLAYERS_DISCONNECTED`, `SERVER_BUSY`), transfert d’hôte, présence et couverture ≥ 85 %.
- Session (cœur) `internal/session` : registre global routeur, acteur de room sérialisé par boîte aux lettres, `seq` monotone, orchestration lobby/moteur, traitement des actions et du forfait, validation ordonnée, diffusion des événements puis vues filtrées, retour `GAME_END` → `LOBBY` et rematch.
- Tests session (cœur) : création/join/start, flux d’actions, erreurs sans consommation de `seq`, forfait, fin de partie/rematch, concurrence et couverture ≥ 85 %.

### Changed

- Migration des derniers usages JSON du serveur et de `version` vers `encoding/json/v2`.
- Modernisation Go : `slices.Contains`, `maps.Copy`, `min`, `range` sur entier, `reflect.TypeFor`/`Type.Fields`, migration de `math/rand` vers `math/rand/v2` et activation du linter `modernize`.

### Fixed

- Concurrence SQLite : ajout de `_txlock=immediate` au DSN pour sérialiser les transactions et éviter `SQLITE_BUSY` lors des resets concurrents ; `scripts/check-coverage.sh` affiche désormais la sortie de `go test` en cas d'échec.
- Migration du protocole vers `encoding/json/v2` et `encoding/json/jsontext` (`jsontext.Value` à la place de `json.RawMessage`).
