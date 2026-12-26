# skulldo

Jeu de plateau **Skull** (Hervé Marly) en ligne : serveur **Go** autoritaire, client **Godot 4.8**, échanges en **WebSocket + JSON**.

> **Statut :** cadre documentaire `draft v1` — décisions v1 actées, **aucune implémentation n'existe encore** ; points ouverts listés dans les specs.
> Les specs sont la source de vérité du projet.

## Documentation

| Ordre | Document | Contenu |
|---|---|---|
| 1 | [regles_skull.md](documentation/regles_skull.md) | Règles officielles de *Skull* (référence) |
| 2 | [spec_moteur.md](documentation/spec_moteur.md) | Machine à états pure : états, actions, événements, invariants, forfait |
| 3 | [spec_archi.md](documentation/spec_archi.md) | Architecture, stack, découpage serveur, règles de dépendance, phases |
| 4 | [spec_protocole.md](documentation/spec_protocole.md) | Protocole WebSocket/JSON : comptes, lobby, actions, événements, vues, erreurs |
| 5 | [spec_session.md](documentation/spec_session.md) | Cycle de vie serveur : rooms, présence, grâce, forfait, concurrence, arrêt |
| 6 | [spec_persistance.md](documentation/spec_persistance.md) | SQLite : comptes, jetons, réinitialisation par email, SMTP |
| 7 | [spec_tests.md](documentation/spec_tests.md) | Stratégie et outillage de tests, invariants, couverture, CI |
| 8 | [spec_client_godot.md](documentation/spec_client_godot.md) | Client Godot 4.8 : architecture, écrans, réseau, reconnexion, animations, tests GUT |
| 9 | [ops.md](documentation/ops.md) | Exploitation : VPS Docker Compose, Caddy, SigNoz, sauvegardes SQLite, CI/CD |
| 10 | [ROADMAP.md](ROADMAP.md) | Roadmap de développement détaillée, tâche par tâche, par phases |

## Prérequis

- **Go** : version à figer dans `go.mod` à l'initialisation du module.
- **Godot 4.8** : client (phase ultérieure).
- **SQLite** : fichier local via le driver Go, aucun service externe.
- **SMTP** : serveur local type Mailpit pour le développement des emails de réinitialisation.
- **Déploiement** : VPS Docker Compose avec Caddy et SigNoz existants (voir [ops.md](documentation/ops.md)).

## Démarrage (une fois le code initialisé)

```bash
go run ./cmd/skulldo-server
go test ./... -race -count=1
```

Commandes complètes (couverture, lint, fuzzing) : [spec_tests.md](documentation/spec_tests.md) §7.

## Contribution

Conventions, workflow et Definition of Done : [CONTRIBUTING.md](documentation/CONTRIBUTING.md).
