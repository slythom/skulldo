# Spec — Tests skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** stratégie, outillage, organisation, cas de tests et qualité pour toutes les couches serveur/moteur/protocole/session/persistance.
> **Références :** [spec_archi.md](spec_archi.md) · [spec_moteur.md](spec_moteur.md) · [spec_protocole.md](spec_protocole.md) · [spec_session.md](spec_session.md) · [spec_persistance.md](spec_persistance.md)

**Décisions structurantes actées :**

- Assertions : **`testify`** (`assert` / `require`).
- Propriétés et séquences d'actions : **`pgregory.net/rapid`** (génération typée, *shrinking*, *stateful testing*) + **fuzzing natif Go** (`testing.F`) pour les entrées brutes.
- Intégration : **vrais composants** — serveur `httptest`, SQLite dans `t.TempDir()`, faux serveur SMTP local, vrais clients WebSocket, horloge et RNG injectés.
- Couverture : **seuils par couche** — moteur ≥ 95 % (100 % des invariants §7 couverts par des tests dédiés), protocole/vues ≥ 85 %, session ≥ 85 %, persistance/email ≥ 85 %.
- Déterminisme : **aucun `time.Sleep`** ; horloge injectée, RNG seedé, timers pilotés manuellement.

---

## 1. Principes

### 1.1 Les tests sont la spec exécutable

- Chaque invariant de `spec_moteur.md` §7, chaque règle de protocole, chaque cas limite de `spec_session.md` et chaque garantie de `spec_persistance.md` doit avoir au moins un test dédié.
- Un bug corrigé donne toujours un **test de régression** qui échouait avant le correctif.
- Les exemples JSON des specs servent de base aux tests de sérialisation/vues (golden ou cas explicites).

### 1.2 Déterministe et rapide

- **Aucun appel direct à `time.Now()`** dans le code testé : passer par une interface `Clock` injectée (`Now()`, `AfterFunc(...)`).
- **Aucun RNG global** : le moteur reçoit une source aléatoire injectée (premier joueur, mélanges) ; les tests fixent la graine.
- **Aucun `time.Sleep`** : les tests asynchrones attendent sur des canaux, des contextes ou une horloge manuelle (`Advance(d)` exécute les timers dans l'ordre).
- **Aucun accès réseau externe** : le SMTP de test est un faux serveur local ; le serveur HTTP/WS est un `httptest.Server`.
- Les tests unitaires doivent rester rapides (millisecondes) ; les tests d'intégration sont isolés et parallélisables avec `t.TempDir()`.

### 1.3 Tester les contrats, pas les détails

- Tester en priorité l'API publique (`package engine_test`, `package protocol_test`, etc.) et les invariants.
- Les tests boîte blanche (`package engine`) sont réservés aux invariants internes difficiles à observer autrement.
- Ne jamais asserter sur le texte d'un `message` d'erreur : asserter sur le `code` / le type d'erreur.
- Préférer les composants réels (SQLite, JSON, moteur) aux mocks ; les fakes servent aux frontières non déterministes (horloge, RNG, SMTP, WebSocket côté client).

---

## 2. Outillage

| Outil | Usage |
|---|---|
| `testing` (stdlib) | Structure des tests, sous-tests, `t.Run`, `t.Cleanup`, `t.TempDir`, benchmarks, fuzzing `testing.F`. |
| `github.com/stretchr/testify` | `assert` pour les vérifications non bloquantes, `require` pour les préconditions bloquantes. `mock`/`suite` uniquement si un besoin réel apparaît. |
| `pgregory.net/rapid` | Tests de propriétés du moteur : générateurs typés, shrinking automatique, tests *stateful* de la machine à états. |
| `testing.F` (fuzzing natif) | Décodage JSON/protocole, séquences d'actions aléatoires, robustesse (pas de panique, invariants préservés). |
| `net/http/httptest` | Serveur HTTP/WebSocket réel en mémoire pour les tests d'intégration. |
| SQLite (`modernc.org/sqlite`) | Vraie base temporaire par test (`t.TempDir()`), migrations appliquées. |
| Faux serveur SMTP local | Sink in-process (ou Mailpit en manuel) qui capture les emails envoyés ; aucune dépendance externe. |
| `go test -race` | Détection des courses, obligatoire en CI. |
| `go vet` / `golangci-lint` | Qualité statique ; configuration lint détaillée dans une spec dédiée ou `ops`. |

- `testify/mock` n'est pas le mécanisme par défaut : le moteur, le protocole et SQLite sont testés en vrai. Les fakes sont écrits à la main (petites interfaces : `Clock`, `SMTP`).
- `go.uber.org/goleak` peut être ajouté en `TestMain` des paquets `session`/`server` pour détecter les fuites de goroutines ; optionnel, non requis en v1.

---

## 3. Organisation des tests

```text
internal/
  engine/
    engine_test.go          # états, transitions, actions, erreurs
    invariants_test.go      # un test par invariant §7
    property_test.go        # rapid : propriétés + stateful
    fuzz_test.go            # fuzzing natif
    testdata/               # scénarios, goldens éventuels
  protocol/
    protocol_test.go        # enveloppes, sérialisation, validation
    events_test.go          # catalogue d'événements, séquences
    auth_test.go            # comptes, jetons, reset (messages)
    testdata/golden/        # vues/événements JSON de référence
  view/
    view_test.go            # filtrage par joueur, visibilité public/privé
    leak_test.go            # aucune fuite d'information cachée
  lobby/
    lobby_test.go           # create/join/leave/kick, hôte, codes de room
    rules_test.go           # RulesConfig, fusion partielle, validation
    start_test.go           # conditions de start_game, joueurs connectés
  session/
    room_test.go            # cycle de partie, GAME_END → LOBBY, rematch, TTL
    grace_test.go           # grâce, forfait, suspension des timers
    concurrency_test.go     # sérialisation, seq, race
    shutdown_test.go        # arrêt propre
  store/
    migrations_test.go      # migrations, schéma, contraintes
    accounts_test.go        # comptes, mots de passe, unicité
    sessions_test.go        # jetons, expiration glissante, révocation
    reset_test.go           # réinitialisation, SMTP, anti-énumération
  mail/
    smtp_test.go            # envoi SMTP contre faux serveur
  testutil/
    clock.go                # horloge manuelle
    smtp.go                 # faux serveur SMTP
    ws.go                   # client WebSocket de test
    scenario.go             # exécuteur de scénarios JSON
    golden.go               # comparaison/mise à jour de goldens
  server/
    e2e_test.go             # tests de bout en bout multi-clients
```

- Les helpers partagés vivent dans `internal/testutil` (jamais dans le code de production).
- Les fixtures et goldens sont dans des dossiers `testdata/` locaux au paquet concerné.
- Nommage des tests : `Test<Type>_<Comportement>` (ex. `TestEngine_StartChallenge_AlwaysLegal`, `TestSession_DisconnectGrace_ExpiresToForfeit`).
- Sous-tests table-driven avec `t.Run("...", ...)` ; `t.Parallel()` autorisé si chaque test a ses propres données, sa propre base et sa propre horloge.

### 3.1 Horloge de test

```go
type Clock interface {
    Now() time.Time
    AfterFunc(d time.Duration, f func()) Timer
}
```

- Implémentation de production : `time.Now`, `time.AfterFunc`.
- Implémentation de test : horloge manuelle ; `Advance(d)` avance le temps et exécute les timers dus dans l'ordre chronologique.
- Utilisée par : timers de grâce, TTL de room, expiration glissante des jetons, durée de vie des jetons de réinitialisation, rate limiting.
- Les timestamps écrits en base sont fournis par l'horloge (`clock.Now()`), jamais par `time.Now()` dans le dépôt.

### 3.2 RNG de test

- Le moteur reçoit une source aléatoire injectée pour le choix du premier joueur et les mélanges.
- Les tests fixent une graine (ex. `42`) pour des scénarios reproductibles ; les tests de propriétés utilisent la génération `rapid`.
- En production, la graine est tirée de `crypto/rand` au démarrage du serveur.

---

## 4. Stratégie par couche

### 4.1 Moteur (`internal/engine`)

**Tests unitaires ciblés**

- Pour chaque état : actions légales/illégales, acteur attendu/non attendu, arguments invalides, rejet **sans mutation** (comparer l'état avant/après).
- Tables de transition : `(état, action, acteur, args) → (nouvel état, événements attendus, erreur éventuelle)`.
- Cas nominaux et cas limites de `spec_moteur.md` :
  - `ROUND_PREP` simultané, joueur qui a déjà posé ;
  - `PLACE_OR_CHALLENGE` main vide → seule `StartChallenge` ;
  - `BIDDING` : enchère max, tous les autres passent, joueur ayant passé, lanceur jamais réinterrogé à tort ;
  - `REVEAL_OWN` : ordre sommet→base, arrêt à `target` avant épuisement, passage à `REVEAL_OTHERS` ;
  - `REVEAL_OTHERS` : choix libre, cible sans disque caché, assertion défensive ;
  - `PENALTY` : crâne adverse (choix aveugle), crâne propre (choix éclairé), élimination, `LAST_CHANCE_OFFER` ;
  - `DESIGNATE_FIRST_PLAYER` ;
  - `ROUND_END` : récupération des disques, `mat_flipped`, victoire par défis, victoire par dernier survivant, premier joueur suivant ;
  - `Forfeit` : tous les cas de §4.12 (manche continue, manche bloquante, dernier survivant, crâne solitaire, chooser éliminé, cible devenue impossible) ;
  - cas de `spec_moteur.md` §8 (double élimination, dernier disque, ordre de résolution).
- **Aucune assertion sur les événements cachés** : les événements sont testés structurellement (types et champs), le filtrage par joueur est testé dans `view`.

**Tests de propriétés (`rapid`)**

- `TestEngine_InvariantsHold`: génère une partie (3 à 6 joueurs, `RulesConfig` valide), puis une séquence d'actions (légales et illégales, y compris `Forfeit`) ; après chaque étape, vérifie les 11 invariants §7 et l'absence de panique.
- `TestEngine_IllegalActionDoesNotMutate`: une action rejetée laisse l'état strictement identique (copie profonde ou sérialisation avant/après).
- `TestEngine_Terminates`: le générateur n'émet que des actions **légales** (ou le compteur ne compte que les actions **acceptées**) ; toute partie atteint `GAME_END` en un nombre borné d'actions acceptées (borne de sécurité élevée, par ex. 10 000) ; la terminaison repose sur la règle du crâne solitaire toujours active.
- `TestEngine_EventsSequence`: pour chaque action acceptée, les événements émis sont ordonnés et cohérents avec l'état résultant.
- Tests *stateful* `rapid` pour la machine à états : générer un modèle abstrait (compteurs, joueurs, tours) et comparer le moteur réel au modèle après chaque action.

**Fuzzing natif**

- `FuzzEngineActionSequence`: transforme des octets en suite déterministe de choix d'actions/paramètres, l'applique à une partie et vérifie qu'aucune panique ni violation d'invariant ne survient.
- `FuzzProtocolDecode` (dans `internal/protocol`) : décodage d'octets arbitraires en messages/actions ; pas de panique, erreur typée stable.
- Seed corpus commité dans `testdata/fuzz/` ; en CI, smoke court (`-fuzztime=10s` par cible) ; en local/nightly, campagnes plus longues.
- Les échecs de fuzzing sont ajoutés au corpus et deviennent des tests de régression.

### 4.2 Protocole et vues (`internal/protocol`, `internal/view`)

**Sérialisation**

- Aller-retour encode/décode pour chaque type de message client→serveur et serveur→client, chaque `view`, chaque `event`.
- Champs inconnus ignorés côté client (compatibilité ascendante) ; champs inconnus rejetés dans `args` d'action et `rules`.
- Messages malformés (JSON invalide, `type` inconnu, champs manquants, types faux) → `PROTOCOL_ERROR` / `INVALID_ARGS` / `INVALID_RULES`, sans panique.
- Les exemples JSON de `spec_protocole.md` sont parsés et validés (test de non-divergence documentaire).

**Filtrage et information cachée**

- Pour chaque état et chaque joueur, construire la vue et vérifier structurellement :
  - `self.hand` ne contient que les disques consultables par ce joueur ;
  - les piles ne sont jamais exposées (ni à leur propriétaire tant qu'elles sont empilées) ;
  - `players[]` ne contient que les compteurs publics ;
  - `legal_actions` ne concerne que le destinataire ;
  - `DiscDiscarded.disc` n'est présent que dans la copie du Challenger ;
  - `InitialDiscPlaced`, `DiscPlaced`, `ChallengeStarted`, `BidPlaced` ne contiennent jamais de nature de disque caché ;
  - `DiscRevealed` est le seul événement public contenant une nature de disque.
- Test de fuite systématique : sur une partie scriptée complète, collecter tous les messages reçus par chaque joueur et vérifier qu'aucun ne contient une information à laquelle il n'a pas droit.
- Golden tests pour les vues/événements de référence (`testdata/golden/`) : comparaison JSON exacte, mise à jour contrôlée via un flag `-update` et relecture obligatoire du diff.

**Erreurs**

- Chaque code d'erreur de `spec_protocole.md` §9.1 a au moins un test déclencheur.
- Ordre de validation d'une action (auth → partie → état → acteur → args) vérifié par des cas où plusieurs erreurs sont possibles.
- Après une erreur d'action, la `view` courante (même `seq`) est bien renvoyée, sans événement ni consommation de `seq`.

### 4.3 Lobby (`internal/lobby`)

- **Création / codes** : génération de code à 6 caractères (alphabet sans caractères ambigus), unicité, collision → nouvelle tentative, `max_rooms` → `SERVER_BUSY`.
- **Join / leave / kick** : code insensible à la casse, `ROOM_NOT_FOUND`, `ROOM_FULL`, `ROOM_IN_GAME`, `ALREADY_IN_ROOM`, `NOT_IN_ROOM`, `NOT_HOST` ; renumérotation contiguë des `id` en `LOBBY` ; dernier départ explicite → destruction immédiate ; transfert d'hôte (préférence pour un joueur connecté).
- **Règles (`RulesConfig`)** : fusion partielle avec les défauts, clés inconnues (`lone_skull_elimination`, `challenges_to_win`) rejetées (`INVALID_RULES`), `double_elimination_first_player` limité à `next_after_challenger`, validation des types/valeurs, config figée au `start_game`, `update_room` réservé à l'hôte en `LOBBY`.
- **Démarrage** : hôte uniquement, 3 à 6 joueurs, tous connectés (`NOT_ENOUGH_PLAYERS`, `PLAYERS_DISCONNECTED`), `first_player` optionnel membre de la room (`INVALID_ARGS`).
- **Présence** : mise à jour de `connected` et diffusion `room` ; un joueur qui se déconnecte en `LOBBY` reste membre, l'hôte est transféré si nécessaire.
- **Sérialisation** : toutes ces opérations passent par l'acteur de room ; aucune course avec le démarrage de partie.

### 4.4 Session (`internal/session`)

- **Cycle de partie** : `start_game` → `IN_GAME`, `GAME_END` → `LOBBY` (rematch), destruction de room, arrêt propre ; la partie est orchestrée par l'acteur de room.
- **TTL** : en `IN_GAME`, démarre dès qu'aucun joueur **non éliminé** n'est connecté (même avec des spectateurs éliminés connectés) ; en `LOBBY`, dès qu'aucun membre n'est connecté ; annulé à la reconnexion pertinente ; expiration détruit la room et envoie `room_left` (`room_closed`) aux spectateurs éventuellement connectés.
- **Grâce et forfait** :
  - déconnexion en `IN_GAME` → timer ; reconnexion avant expiration → annulation ; expiration → `Forfeit` ;
  - timers suspendus si aucun joueur non éliminé connecté ; reprise avec le **temps restant conservé** ;
  - course timer/reconnexion sérialisée (génération `disconnect_epoch`) ;
  - acteur attendu déjà éliminé → action par défaut (`DesignateFirstPlayer` suivant / `PickDiscToDiscard(0)`) ;
  - `forfeit` explicite, `ALREADY_ELIMINATED`, `NOT_IN_GAME`, `GAME_OVER` ;
  - joueur forfait reste membre éliminé et continue de recevoir les vues.
- **Révocation** : `reset_password` ferme les autres WebSockets actives du compte (`4003`), sans fermer la connexion de reset ; si cette connexion était authentifiée en room, elle est détachée et traitée comme une déconnexion (grâce) ; en partie, cela déclenche le flux de déconnexion/grâce.
- **Concurrence** : actions simultanées de plusieurs clients sérialisées par l'acteur de room ; `seq` strictement croissant ; une seule vue/événement par transition ; aucun accès concurrent au moteur ; tests exécutés avec `-race`.
- **Arrêt propre** : fermeture `1001`, drain borné, annulation des timers, destruction des rooms.
- **Limites** : `max_rooms` → `SERVER_BUSY`, rate limiting → `RATE_LIMITED`, taille max, heartbeat.
- **Reconnexion** : `welcome` + `room` + `view`, sans rejeu d'événements ; `4002` sur session remplacée, `4003` sur session révoquée.

### 4.5 Persistance et email (`internal/store`, `internal/mail`)

- **Base réelle** : chaque test crée une base SQLite dans `t.TempDir()`, applique les migrations et la ferme en `t.Cleanup`.
- **Migrations** : application dans l'ordre, idempotence (relancer ne réapplique pas), échec → rollback et erreur.
- **Comptes** : unicité pseudo/email (insensible à la casse), validation, hash Argon2id vérifiable, login par pseudo ou email, `INVALID_CREDENTIALS` identique pour compte inconnu et mauvais mot de passe.
- **Sessions** : jeton en clair jamais stocké (seul le hash SHA-256 l'est), expiration glissante à chaque `hello`, `logout` ne révoque que le jeton courant, jeton expiré/révoqué refusé, nettoyage des lignes anciennes.
- **Réinitialisation** :
  - `request_password_reset` : réponse générique identique pour email connu/inconnu (pas d'énumération) ; email envoyé au faux SMTP uniquement si le compte existe ; nouveau jeton révoque les précédents ;
  - jeton valable 1 h (horloge injectée), usage unique, `INVALID_RESET_TOKEN` sinon ;
  - `reset_password` : mot de passe mis à jour, toutes les sessions révoquées, autres connexions WebSocket actives du compte fermées avec `4003` (la connexion de reset reste ouverte), aucun login automatique ;
  - échec SMTP : réponse générique, erreur loguée, pas de crash.
- **Concurrence** : deux inscriptions simultanées sur le même pseudo/email → un seul succès ; deux utilisations simultanées du même jeton de reset → une seule réussit (transaction).
- **Persistance au redémarrage** : rouvrir le fichier SQLite et vérifier que comptes et jetons valides sont toujours utilisables.
- **SMTP** : le faux serveur capture sujet/corps/destinataire ; vérifier qu'aucun mot de passe n'apparaît dans l'email ; TLS/STARTTLS testé avec un serveur local de test (ou test unitaire de configuration).
- **Sécurité SQL** : requêtes paramétrées (test avec pseudo/email contenant des caractères SQL).

### 4.6 Bout en bout (`internal/server`)

Serveur réel (`httptest.NewServer`) + base SQLite temporaire + faux SMTP + horloge/RNG injectés + vrais clients WebSocket.

Scénarios minimaux :

1. `register` → `session` → reconnexion `hello` avec jeton → `welcome` authentifié.
2. `login` par pseudo et par email ; mauvais mot de passe → `INVALID_CREDENTIALS`.
3. Réinitialisation complète : `request_password_reset` → email capturé → `reset_password` → ancien jeton refusé, WebSocket active du compte fermée `4003`, connexion de reset toujours ouverte → `login` avec le nouveau mot de passe.
4. Créer une room, rejoindre à 3, `start_game`, jouer une manche complète jusqu'à `GAME_END`, rematch.
5. Reconnexion en cours de partie : réception `room` + `view` courante, aucun événement rejoué.
6. Déconnexion puis expiration de la grâce : `PlayerEliminated` (`forfeit`), suite de la partie, joueur toujours membre.
7. `forfeit` explicite, puis `forfeit` une seconde fois → `ALREADY_ELIMINATED`.
8. Déconnexion de l'hôte en `LOBBY` → transfert d'hôte.
9. Expiration du TTL de room (horloge manuelle) → room détruite, compte libre.
10. Arrêt propre du serveur → fermeture `1001`, redémarrage → `welcome` sans room.
11. Partie scriptée à 4 joueurs : vérifier qu'aucun client ne reçoit de main/pile d'un autre ni la nature d'un disque défaussé (hors Challenger).
12. Reset depuis une connexion authentifiée en room : `reset_password` laisse la connexion ouverte, renvoie `password_reset` puis `session { account: null }`, détache la connexion de la room et déclenche la grâce ; les autres connexions du compte sont fermées `4003`.
13. TTL avec spectateur éliminé connecté : tous les joueurs non éliminés se déconnectent, un éliminé reste connecté ; le TTL expire → le spectateur reçoit `room_left` (`room_closed`) et la room est détruite.

- Les tests E2E attendent les messages sur des canaux avec timeout de test généreux ; ils n'utilisent jamais `time.Sleep` et pilotent les timers via l'horloge injectée.
- Un scénario JSON peut être partagé entre tests moteur et E2E (`internal/testutil/scenario.go`).

---

## 5. Correspondance invariants → tests

| # | Invariant (`spec_moteur.md` §7) | Tests dédiés |
|---|---|---|
| 1 | Joueur éliminé jamais acteur/cible, sauf dernière action de résolution | `TestEngine_EliminatedNeverActs`, propriété `TestEngine_InvariantsHold` |
| 2 | Total disques diminué uniquement par défausse, crâne solitaire ou forfait | `TestEngine_DiscCountChanges`, propriété |
| 3 | Toujours exactement un Challenger à la fin des enchères | `TestEngine_BiddingEndsWithChallenger` (max, tous passent, éliminations/forfaits) |
| 4 | `target ≤ total_discs_on_mats` | `TestEngine_TargetBounded`, propriété |
| 5 | Ordre de révélation propre sommet→base | `TestEngine_RevealOwnOrder` |
| 6 | Plus aucune pose après le premier `StartChallenge` | `TestEngine_NoPlaceAfterChallenge`, propriété |
| 7 | Joueur ayant passé ne peut plus enchérir | `TestEngine_PassedCannotBid`, propriété |
| 8 | Fin de manche : tous les disques non perdus reviennent en main | `TestEngine_RoundEndRecovery` |
| 9 | La partie se termine toujours | `TestEngine_Terminates` (rapid, borne d'actions) |
| 10 | Les événements publics ne révèlent jamais un disque caché | `TestView_NoHiddenInfoLeak`, `TestProtocol_PublicEvents`, golden |
| 11 | Un forfait ne laisse jamais une manche bloquée | `TestEngine_Forfeit_*` (par état), propriété avec forfaits aléatoires |

Chaque ligne de ce tableau doit rester vraie à mesure que la spec évolue : ajouter un invariant impose d'ajouter sa ligne et ses tests.

---

## 6. Fixtures et scénarios

- Format de scénario JSON (`testdata/scenarios/*.json`), exécutable par le moteur et par le serveur :

```json
{
  "seed": 42,
  "players": ["alice", "bob", "carol"],
  "rules": {
    "last_chance_disc": false,
    "double_elimination_first_player": "next_after_challenger"
  },
  "steps": [
    { "actor": 0, "action": "PlaceInitialDisc", "args": { "disc": "flower" } },
    { "actor": 1, "action": "PlaceInitialDisc", "args": { "disc": "skull" } },
    { "actor": 2, "action": "PlaceInitialDisc", "args": { "disc": "flower" } }
  ]
}
```

- Un scénario peut spécifier des étapes `expect_error` (code attendu) et des `disconnect`/`forfeit`/`advance_ms` pour les tests de session.
- Goldens : vues/événements JSON dans `testdata/golden/`, mis à jour via un helper `-update` ; toute modification de golden doit être relue (elle traduit un changement de contrat).
- Les fixtures ne contiennent jamais de secrets réels ; les emails de test utilisent des domaines réservés (`@example.com`).

---

## 7. Couverture et CI

### 7.1 Seuils

| Couche | Paquets | Seuil |
|---|---|---|
| Moteur | `internal/engine` | **≥ 95 %** + les 11 invariants couverts par des tests dédiés |
| Protocole / vues | `internal/protocol`, `internal/view` | **≥ 85 %** |
| Lobby | `internal/lobby` | **≥ 85 %** |
| Session | `internal/session` | **≥ 85 %** |
| Persistance / email | `internal/store`, `internal/mail` | **≥ 85 %** |

- La couverture est mesurée sur les tests unitaires + intégration (`go test ./... -coverprofile`), hors `cmd/` et code généré.
- Les tests E2E contribuent à la couverture mais ne remplacent pas les tests ciblés par couche.
- Le seuil du moteur est un plancher : les tests d'invariants et de propriétés priment sur le chiffre.

### 7.2 Pipeline CI (PR)

Commandes de référence :

```bash
go vet ./...
golangci-lint run
go test ./... -race -count=1
go test ./internal/engine/...    -coverprofile=cover-engine.out
go test ./internal/protocol/...  -coverprofile=cover-protocol.out
go test ./internal/view/...      -coverprofile=cover-view.out
go test ./internal/lobby/...     -coverprofile=cover-lobby.out
go test ./internal/session/...   -coverprofile=cover-session.out
go test ./internal/store/...     -coverprofile=cover-store.out
go test ./internal/mail/...      -coverprofile=cover-mail.out
# Smoke fuzzing (10 s par cible)
go test ./internal/engine   -run=^$ -fuzz=FuzzEngineActionSequence -fuzztime=10s
go test ./internal/protocol -run=^$ -fuzz=FuzzProtocolDecode     -fuzztime=10s
```

- Les seuils de couverture sont vérifiés par un petit script CI (`go tool cover -func`) qui échoue si une couche passe sous son seuil.
- `-race` est obligatoire sur tous les tests.
- Un échec de fuzzing est bloquant ; le corpus minimal est conservé dans `testdata/fuzz/`.
- En nightly : campagnes de fuzzing plus longues (minutes) et tests `-count=10` sur lobby/session/persistance.

### 7.3 Definition of Done

- Toute nouvelle fonctionnalité a ses tests unitaires et, si elle touche un contrat, ses tests de protocole/E2E.
- Tout bug corrigé a un test de régression.
- Les invariants §7 et la table §5 restent à jour.
- `go test ./... -race` passe, les seuils de couverture sont respectés.
- Aucun `time.Sleep`, aucune dépendance réseau externe, aucun test désactivé sans justification.
- Les goldens modifiés ont été relus.
- Les exemples JSON de `spec_protocole.md` restent valides (test documentaire).

---

## 8. Anti-patterns

- **`time.Sleep`** pour attendre un timer ou un message : utiliser l'horloge injectée ou un canal.
- **RNG non seedé** : rendre les scénarios reproductibles.
- **Partager une base SQLite ou une room entre tests parallèles** : une base/room par test, `t.TempDir()`, `t.Cleanup`.
- **Asserter sur les messages d'erreur** : asserter sur les codes (`ILLEGAL_ACTION`, `INVALID_ARGS`, etc.).
- **Mocker le moteur ou SQLite** : les tester en vrai ; mocker uniquement les frontières non déterministes (horloge, SMTP, réseau externe).
- **Golden mis à jour sans relecture** : un diff de golden est un changement de contrat.
- **Tests qui dépendent de l'ordre d'exécution** ou d'un état global.
- **Fuzzing uniquement en local** : au moins un smoke fuzzing en CI.
- **Tester des détails d'implémentation** (champs privés, structure interne) sans nécessité d'invariant.

---

## 9. Renvois, hors périmètre et points ouverts

- **Tests du client Godot** (scènes, animations, UI) : stratégie GUT couverte par [spec_client_godot.md](spec_client_godot.md) §8.
- **Tests détaillés de lobby** : couverts par §4.3 ; le paquet `lobby` reste distinct de `session` (cf. `spec_archi.md` §3).
- **Benchmarks de performance et profils** : à ajouter quand le serveur sera implémenté (packages `bench_test.go`, `go test -bench`).
- **Tests de charge / stress multi-clients** : hors v1, à définir avec [ops.md](ops.md).
- **Tests de sécurité offensifs / pentest** : hors v1 ; `govulncheck` et analyse statique restent en CI.
- **Configuration détaillée de `golangci-lint`** : spec lint/CI ou [ops.md](ops.md).
