# Contribuer à skulldo

> **Statut :** cadre documentaire `draft v1` — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> Ce document complète le [README.md](../README.md) et les spécifications ; en cas de doute sur une règle ou un comportement, la spec concernée fait foi.

---

## 1. Documentation et source de vérité

- Les spécifications à la racine sont la **source de vérité** : [spec_archi.md](spec_archi.md), [spec_moteur.md](spec_moteur.md), [spec_protocole.md](spec_protocole.md), [spec_session.md](spec_session.md), [spec_persistance.md](spec_persistance.md), [spec_tests.md](spec_tests.md).
- Toute décision nouvelle ou changement de comportement doit être reporté dans la spec concernée, puis répercuté dans les renvois entre specs.
- En cas de divergence entre le code et une spec : corriger l'un ou l'autre, ne jamais laisser diverger.
- Les exemples JSON de `spec_protocole.md` doivent rester valides et cohérents avec les tests.

## 2. Langue et nommage

- **Documentation** en français.
- **Code** : identifiants en anglais.
- États et actions du moteur en `PascalCase` (`PLACE_OR_CHALLENGE`, `StartChallenge`).
- Événements en `PascalCase` (`DiscPlaced`), codes d'erreur en `UPPER_SNAKE_CASE` (`ILLEGAL_ACTION`).
- Messages et champs JSON en `snake_case` ; types de disque en minuscules (`flower`, `skull`, `last_chance`).
- Tests : `Test<Type>_<Comportement>` (ex. `TestEngine_StartChallenge_AlwaysLegal`).

## 3. Architecture et dépendances

Règles de `spec_archi.md` §3 :

- `engine` n'importe que la stdlib (machine à états pure, aucun I/O, aucun temps, aucun réseau).
- `session` connaît `engine` et `protocol`, jamais l'inverse.
- `view` est la seule couche qui produit ce que voient les clients (filtrage de l'information cachée).
- `store` et `mail` ne connaissent ni `engine` ni `protocol` ; `session` les orchestre.
- Toute mutation de partie passe par une action du moteur ; la session ne modifie jamais l'état de jeu directement.

## 4. Workflow Git

- Travailler sur une branche dédiée (une branche par sujet) ; commits courts et ciblés.
- Message de commit : expliquer le **pourquoi** plutôt que le **quoi**.
- Ne jamais commiter de secrets (mots de passe, jetons, identifiants SMTP, fichiers de configuration locaux).
- Ne pas pousser sans demande explicite.
- Avant de commiter : `git status`, `git diff`, vérifier l'absence de fichiers générés ou temporaires.

## 5. Tests et qualité

Voir [spec_tests.md](spec_tests.md) pour la stratégie complète.

- Toute nouvelle fonctionnalité arrive avec ses tests unitaires et, si elle touche un contrat, ses tests de protocole/E2E.
- Tout bug corrigé arrive avec un test de régression.
- Les invariants de `spec_moteur.md` §7 sont couverts par des tests dédiés (`spec_tests.md` §5).
- Aucun `time.Sleep` : horloge injectée et RNG seedé.
- Les tests doivent passer avec `-race` :

```bash
go vet ./...
golangci-lint run
go test ./... -race -count=1
```

- Seuils de couverture par couche (`spec_tests.md` §7.1) :

| Couche | Paquets | Seuil |
|---|---|---|
| Moteur | `internal/engine` | ≥ 95 % + 11 invariants couverts |
| Protocole / vues | `internal/protocol`, `internal/view` | ≥ 85 % |
| Lobby | `internal/lobby` | ≥ 85 % |
| Session | `internal/session` | ≥ 85 % |
| Persistance / email | `internal/store`, `internal/mail` | ≥ 85 % |

- Smoke fuzzing (CI) :

```bash
go test ./internal/engine   -run=^$ -fuzz=FuzzEngineActionSequence -fuzztime=10s
go test ./internal/protocol -run=^$ -fuzz=FuzzProtocolDecode     -fuzztime=10s
```

## 6. Sécurité et configuration

- Mots de passe : Argon2id uniquement, jamais en clair ni logués.
- Jetons : opaques, stockés hachés (SHA-256) côté serveur, jamais dans les URLs ni les logs.
- Emails de réinitialisation : réponse générique (pas d'énumération de comptes), jeton à usage unique, 1 h.
- SMTP : TLS obligatoire en production (`starttls`/`tls`) ; `none` réservé au développement local.
- La base SQLite ne doit pas être commitée ; fichier hors dépôt, permissions `0600`.
- Les secrets serveur (`smtp_password`, etc.) sont fournis par l'environnement ou un fichier de secrets local, jamais commités.

## 7. Definition of Done

Une contribution est terminée quand :

- [ ] la spec concernée est à jour (ou une nouvelle décision y est reportée) ;
- [ ] les tests couvrent le nouveau comportement et les cas limites ;
- [ ] les tests de régression existent pour tout bug corrigé ;
- [ ] `go test ./... -race` passe et les seuils de couverture sont respectés ;
- [ ] `go vet` et `golangci-lint` passent ;
- [ ] aucun secret ni fichier généré n'est commité ;
- [ ] les exemples JSON de `spec_protocole.md` restent valides ;
- [ ] les goldens éventuellement modifiés ont été relus.

## 8. Hors périmètre v1

Pour mémoire (détails dans les specs) :

- historique de parties et statistiques ;
- vérification d'email, changement d'email/pseudo, suppression de compte, OAuth ;
- spectateurs, replays, bots/IA ;
- multi-instance / PostgreSQL (SQLite mono-instance en v1) ;
- matchmaking et lobby avancé ;
- packaging mobile et exploitation (specs ultérieures).
