# Changelog

Tous les changements notables de skulldo sont documentés dans ce fichier.

Le format s'inspire de [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/)
et le projet suit le [Semantic Versioning](https://semver.org/lang/fr/).

## [Unreleased]

### Added

- Initialisation du module Go `github.com/slythom/skulldo` (`go 1.26.12`).
- Arborescence `cmd/skulldo-server` et paquets `internal/` (`engine`, `protocol`, `view`, `lobby`, `session`, `store`, `mail`, `version`).
- Squelette du serveur : écoute jeu `/ws` (réponse `501` en attendant le protocole), écoute d'administration `/healthz` et `/version`, logs JSON `slog`, arrêt propre sur `SIGINT`/`SIGTERM`.
- Package `internal/version` pour la version et le commit de build.
- `.gitignore`, `.env.example` et workflow CI GitHub Actions (formatage, `go vet`, tests `-race` avec couverture en artefact, build).
- Configuration `golangci-lint`, scan de vulnérabilités `govulncheck` et script `scripts/check-coverage.sh` (seuils par couche) intégrés à la CI.
