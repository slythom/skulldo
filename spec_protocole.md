# Spec — Protocole réseau skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** tout le réseau : transport WebSocket, cycle de connexion, comptes, lobby/rooms, partie (actions, événements, vues).
> **Références :** [regles_skull.md](regles_skull.md) · [spec_moteur.md](spec_moteur.md) · [spec_archi.md](spec_archi.md) · [spec_session.md](spec_session.md) · [spec_persistance.md](spec_persistance.md)
> **Dépendance :** les comptes étant requis dès la v1, la persistance ([spec_persistance.md](spec_persistance.md)) est un prérequis de mise en œuvre.

**Décisions structurantes actées :**

- Transport **WebSocket + JSON**, un message par frame texte.
- La vue est un **snapshot complet** filtré par joueur, renvoyé après chaque action ; `seq` monotone par room.
- `legal_actions` sont **structurées avec bornes** : le client ne fait aucun calcul de règle.
- Le **nombre de disques en main est public** (tranche §8.5 de `spec_moteur.md`) ; seul le contenu des mains est privé.
- Comptes **pseudo + mot de passe**, jeton de session opaque et révocable.
- Les événements sont un **feedback non autoritaire** : la vue fait foi.

---

## 1. Principes

### 1.1 Le serveur est autoritaire, le client est une vue

- Le client n'envoie que des **intentions** (`action`) et des demandes de compte/room.
- Le serveur valide tout : identité de l'acteur (déduite de la session, jamais du payload), état courant, légalité de l'action, arguments.
- Le client n'affiche que ce que le serveur lui envoie. Il ne connaît ni les règles de jeu ni l'état des autres joueurs.

### 1.2 Snapshot complet

- Après chaque action acceptée, chaque joueur connecté reçoit une **vue complète filtrée** de la partie.
- Le client remplace intégralement son état local par la vue reçue.
- Conséquence : la reconnexion et la resynchronisation se réduisent à recevoir la dernière vue. Aucun patch, aucun rejeu d'événements.

### 1.3 Événements non autoritaires

- Les événements décrivent *ce qui vient de se passer* (`DiscPlaced`, `DiscRevealed`, `PlayerEliminated`…) pour piloter animations et sons.
- La `view` reste la seule source de vérité : un client peut ignorer tous les événements sans perdre la cohérence de son état.
- Aucun rejeu d'événements n'est fait à la reconnexion.

### 1.4 Filtrage par destinataire

- Le serveur produit une copie filtrée de chaque `view` et de chaque `event` **par joueur**.
- Une information cachée ne doit **jamais** figurer dans le message d'un joueur qui n'a pas le droit de la connaître (invariants §7.10 de `spec_moteur.md` et §5.5).
- Le filtrage vit dans la couche `view` côté serveur (`spec_archi.md` §3) et nulle part ailleurs.

### 1.5 Périmètre réseau complet

Cette spec couvre tous les messages réseau : handshake, comptes, lobby/rooms, partie. Les politiques de temps (timeouts, forfait, joueur absent, TTL) et la persistance relèvent respectivement de [spec_session.md](spec_session.md) et [spec_persistance.md](spec_persistance.md) ; le protocole prévoit leurs points d'accroche.

---

## 2. Transport

### 2.1 WebSocket

| Élément | Valeur |
|---|---|
| URL | `wss://<host>/ws` (production) · `ws://<host>:<port>/ws` (développement local uniquement) |
| Frames | **texte UTF-8 uniquement**, un objet JSON par frame |
| Frames binaires | non utilisées en v1 ; reçues → `PROTOCOL_ERROR` |
| Taille max d'un message | 16 Kio ; au-delà → close `1009` |
| TLS | obligatoire en production (mots de passe et jetons transitent) |

### 2.2 Conventions JSON

- Noms de champs en `snake_case`.
- `type` de message en `snake_case` (`view`, `event`, `create_room`…).
- États et actions du moteur en `PascalCase`, identiques à `spec_moteur.md` (`PLACE_OR_CHALLENGE`, `StartChallenge`).
- `kind` d'événement en `PascalCase` (`DiscPlaced`).
- `code` d'erreur en `UPPER_SNAKE_CASE` (`ILLEGAL_ACTION`).
- Types de disque en minuscules : `"flower"`, `"skull"`, `"last_chance"`.
- Champs optionnels : omis quand absents. Les champs explicitement nullables sont envoyés à `null`.
- **Compatibilité ascendante :** les clients ignorent les champs inconnus et les `kind` d'événements inconnus ; le serveur rejette les champs inconnus dans `args` d'action et dans `rules` (`INVALID_ARGS`, `INVALID_RULES`).

### 2.3 Heartbeat

- `ping` / `pong` applicatifs, dans les deux sens, avec `id` optionnel recopié.
- Client → serveur : `ping` après 20 s sans aucun message envoyé.
- Serveur → client : `ping` après 20 s sans aucun message envoyé ; le client doit répondre `pong`.
- Serveur : toute connexion sans aucun message reçu pendant 60 s est fermée (close `1001` ou `4000`, selon configuration).
- Ces délais sont des défauts serveur configurables ; ils ne font pas partie du contrat de jeu.

### 2.4 Backpressure

- Un client dont le buffer d'envoi sature est déconnecté plutôt que de recevoir des messages silencieusement perdus.
- La déconnexion est sans perte d'état : le client se reconnecte avec son jeton et reçoit `room` + `view` à jour.

### 2.5 Codes de fermeture WebSocket

| Code | Signification |
|---|---|
| `1000` | Fermeture normale |
| `1001` | Serveur en cours d'arrêt ou connexion inactive |
| `1008` | Violation de protocole (message avant `hello`, JSON invalide, abus) |
| `1009` | Message trop volumineux |
| `1011` | Erreur interne serveur |
| `4000` | Inactivité / timeout applicatif |
| `4001` | Version de protocole non supportée |
| `4002` | Session remplacée par une nouvelle connexion du même compte |
| `4003` | Session révoquée (réinitialisation de mot de passe ou révocation serveur) |

Le motif (`reason`) est informatif et non contractuel.

---

## 3. Versionnement et séquencement

### 3.1 Version de protocole

- Le premier message client, `hello`, porte `"protocol": 1`.
- Le serveur répond `welcome` avec `"protocol": 1`.
- En cas de divergence : le serveur envoie `error` (`UNSUPPORTED_PROTOCOL`), puis ferme avec `4001`.
- **Changements compatibles** (même numéro de version) : ajout de champs optionnels, de types de messages serveur, de `kind` d'événements, de codes d'erreur. Un ancien client doit continuer à fonctionner.
- **Changements incompatibles** : tout ce qui retire/renomme un champ ou change sa sémantique → incrément de version.
- Une migration vers un encodage binaire/MessagePack ferait l'objet d'une version ultérieure ; le modèle de messages reste identique.

### 3.2 `seq`

- Chaque room possède un compteur `seq` entier, initialisé à `0` à la création de la room, **monotone et jamais réinitialisé** tant que la room vit (y compris entre deux parties / rematch).
- `start_game` consomme le premier `seq` (`1`) pour la vue initiale ; chaque **action de jeu acceptée** consomme ensuite le `seq` suivant (y compris `PlaceInitialDisc` d'un seul joueur en `ROUND_PREP` et `forfeit`).
- Les événements et la vue produits par une même action portent tous le **même `seq`** (celui de la vue résultante).
- Les messages `room`, `error`, `welcome`, `session`, `pong` ne consomment pas de `seq` et n'en portent pas.
- Une action rejetée ne consomme pas de `seq`.

### 3.3 Ordre de livraison

Pour une action acceptée, le serveur envoie sur chaque connexion concernée, dans cet ordre :

1. zéro ou plusieurs messages `event` (même `seq`, dans l'ordre chronologique des faits),
2. un message `view` (ce même `seq`).

La livraison WebSocket étant ordonnée par connexion, le client reçoit toujours les événements avant la vue correspondante.

### 3.4 Comment lire une mise à jour (exemple)

Une action acceptée produit toujours deux choses distinctes : le **récit** de ce qui vient de se passer (`event`) et la **photo** de l'état résultant (`view`).

| | `event` | `view` |
|---|---|---|
| Rôle | Raconter l'action | Décrire l'état |
| Question | Que vient-il de se passer ? | Où en est-on maintenant ? |
| Contenu | Fait ponctuel, payload minimal | État complet |
| Destinataires | Tous les joueurs, même contenu public | Chaque joueur, contenu filtré |
| Autoritaire | Non : peut être ignoré | Oui : la vérité |
| Utilisation client | Animations, sons, bannières | Afficher le plateau, activer les actions |
| Si absent | Le jeu reste jouable | Impossible de jouer |

**Exemple.** Trois joueurs : Alice (0), Bob (1), Carol (2). On est en `PLACE_OR_CHALLENGE` (2 disques chacun sur les tapis d'Alice et Bob, 1 sur celui de Carol, soit 5 au total) et c'est à Bob de jouer. Bob envoie :

```json
{ "type": "action", "id": "c-42", "action": "StartChallenge", "args": { "n": 3 } }
```

La transition produit d'abord l'événement (même `seq` que la vue) :

```json
{ "type": "event", "seq": 7, "event": { "kind": "ChallengeStarted", "player": 1, "amount": 3 } }
```

puis la vue filtrée de Carol :

```json
{
  "type": "view",
  "seq": 7,
  "view": {
    "state": "BIDDING",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [2],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 5,
      "challenger": null,
      "target": null,
      "revealed": [],
      "bidding": { "current_bid": 3, "current_bidder": 1, "passed": [] },
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 2,
      "hand": ["flower", "flower", "skull"],
      "legal_actions": [
        { "action": "Bid", "args": { "k": { "min": 4, "max": 5 } } },
        { "action": "Pass", "args": {} }
      ]
    }
  }
}
```

- L'événement dit seulement : « Bob a lancé un défi à 3 ».
- La vue de Carol dit : « maintenant c'est à toi de jouer, tu peux surenchérir entre 4 et 5 ou passer, voici ta main ».
- Alice reçoit **le même événement**, mais une vue différente : `expected_actors` vaut `[2]`, son `self.player_id` vaut `0` et son `self.legal_actions` est vide.
- Le client de Carol utilise l'événement pour l'animation (« défi lancé »), puis la vue pour reconstruire son écran et activer ses actions. S'il ignore l'événement, la vue suffit pour jouer.

Une transition peut produire plusieurs événements (ex. `DiscRevealed`, `ChallengeFailed`, `PlayerEliminated`, `RoundEnded`) pour une seule vue finale : les événements sont ordonnés et précèdent la vue. En cas de divergence, seule la `view` fait foi.

### 3.5 Resynchronisation

- À la (re)connexion dans une partie en cours, le serveur envoie `room`, puis la dernière `view` avec son `seq` courant. Aucun événement n'est rejoué.
- Après une erreur sur une `action`, le serveur renvoie `error`, puis la `view` courante (même `seq`) au demandeur, pour réaligner le client sans changer l'état.

---

## 4. Connexion et comptes

### 4.1 Handshake

1. Ouverture WebSocket.
2. Le client envoie `hello` en premier message.
3. Le serveur répond `welcome`.

Tout message autre que `hello` avant le handshake → `error` (`HELLO_REQUIRED`) puis fermeture `1008`. Un second `hello` → `error` (`PROTOCOL_ERROR`).

```json
{ "type": "hello", "protocol": 1, "token": "opaque-token" }
```

```json
{ "type": "welcome", "protocol": 1, "account": { "username": "alice", "email": "alice@example.com" } }
```

- `token` est optionnel.
- Si `token` est valide, `welcome.account` contient le compte authentifié.
- Si `token` est absent, expiré ou invalide, `welcome.account` vaut `null` : la connexion est **non authentifiée** mais reste ouverte pour permettre `register`/`login`/`request_password_reset`/`reset_password`. Aucune erreur n'est émise pour un jeton invalide.

### 4.2 Comptes

L'objet `account` renvoyé dans `welcome` et `session` est :

```json
{ "username": "alice", "email": "alice@example.com" }
```

| Message | Champs | Effet |
|---|---|---|
| `register` | `username`, `email`, `password` | Crée le compte, authentifie la connexion, renvoie `session` avec jeton |
| `login` | `identifier`, `password` | Authentifie la connexion par pseudo **ou** email, renvoie `session` avec jeton |
| `logout` | — | Révoque le jeton courant ; refuse si le compte est dans une room (`IN_ROOM`) |
| `request_password_reset` | `email` | Demande l'envoi d'un email de réinitialisation ; réponse générique `password_reset_requested` |
| `reset_password` | `token`, `new_password` | Change le mot de passe et révoque toutes les sessions du compte ; réponse `password_reset` |

```json
{ "type": "register", "id": "c-1", "username": "alice", "email": "alice@example.com", "password": "correct-horse-battery" }
```

```json
{ "type": "login", "id": "c-2", "identifier": "alice@example.com", "password": "correct-horse-battery" }
```

```json
{ "type": "session", "account": { "username": "alice", "email": "alice@example.com" }, "token": "opaque-token" }
```

Après `logout`, le serveur répond :

```json
{ "type": "session", "account": null }
```

Réinitialisation de mot de passe :

```json
{ "type": "request_password_reset", "id": "c-3", "email": "alice@example.com" }
```

```json
{ "type": "password_reset_requested" }
```

```json
{ "type": "reset_password", "id": "c-4", "token": "jeton-recopié", "new_password": "nouveau-mot-de-passe" }
```

```json
{ "type": "password_reset" }
```

Règles de validation :

| Champ | Règle | Erreur |
|---|---|---|
| `username` | 3 à 24 caractères, `[A-Za-z0-9_-]`, unicité insensible à la casse | `INVALID_USERNAME`, `USERNAME_TAKEN` |
| `email` | format email valide, ≤ 254 caractères, normalisé en minuscules, unicité insensible à la casse | `INVALID_EMAIL`, `EMAIL_TAKEN` |
| `password` / `new_password` | 8 à 128 caractères | `INVALID_PASSWORD` |
| `login` | `identifier` = pseudo ou email (insensible à la casse) ; couple inconnu ou mot de passe faux → même erreur (pas d'énumération de comptes) | `INVALID_CREDENTIALS` |
| `reset_password` | `token` valide, non utilisé, non expiré | `INVALID_RESET_TOKEN` |

- `register` et `login` sont refusés si la connexion est déjà authentifiée (`ALREADY_AUTHENTICATED`).
- `request_password_reset` et `reset_password` sont autorisés sur une connexion authentifiée ou non. Si la connexion qui envoie `reset_password` était authentifiée, elle n'est pas fermée : son authentification est réinitialisée (le serveur lui envoie `session { account: null }` après `password_reset`) ; si elle était membre d'une room/partie, elle en est détachée et traitée comme une déconnexion normale ([spec_session.md](spec_session.md) §5.6) ; les autres connexions actives du compte sont fermées avec `4003`.
- L'email est requis à l'inscription mais **non vérifié en v1** : il sert à la connexion et à la réinitialisation de mot de passe ([spec_persistance.md](spec_persistance.md) §6.1).
- Le jeton de session est une chaîne opaque aléatoire d'au moins 256 bits, générée par le serveur, stockée hachée côté serveur et jamais loguée. Sa validité est de **30 jours glissants** : chaque `hello` réussi repousse l'expiration ; il est révoqué par `logout`, par une réinitialisation de mot de passe ou par révocation serveur ([spec_persistance.md](spec_persistance.md) §5).
- Le client stocke le jeton de façon persistante (stockage sécurisé de la plateforme) et le renvoie dans `hello.token`.
- La réinitialisation utilise un jeton à usage unique valable 1 h, envoyé par email. `request_password_reset` répond **toujours** `password_reset_requested` (réponse générique, pas d'énumération de comptes). `reset_password` révoque toutes les sessions du compte, **ferme immédiatement les autres connexions WebSocket actives du compte avec le code `4003`** (`SESSION_REVOKED`) et ne connecte pas automatiquement : le joueur doit se reconnecter avec son nouveau mot de passe ([spec_persistance.md](spec_persistance.md) §6, [spec_session.md](spec_session.md) §5.6). La connexion qui a envoyé `reset_password` reste ouverte ; si elle était authentifiée, son authentification est réinitialisée (`session { account: null }`) et elle est détachée de sa room le cas échéant.

### 4.3 Connexions multiples

- Une nouvelle connexion authentifiée avec un jeton valide d'un compte déjà connecté **remplace** l'ancienne : le serveur ferme l'ancienne avec `4002` (`SESSION_REPLACED`) et rattache le compte à la nouvelle connexion.
- L'appartenance éventuelle à une room/partie est conservée ; la nouvelle connexion reçoit `room` et, le cas échéant, `view`.
- L'ancien client ne doit pas se reconnecter automatiquement après `4002`.

### 4.4 Diagramme de séquence

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Serveur
    C->>S: WebSocket open
    C->>S: hello {protocol: 1, token?}
    S-->>C: welcome {protocol: 1, account?}
    C->>S: login / register
    S-->>C: session {account, token}
    C->>S: create_room
    S-->>C: room (LOBBY)
    C->>S: join_room {code}
    S-->>C: room (diffusé à tous les membres)
    C->>S: start_game
    S-->>C: room (IN_GAME)
    S-->>C: event(s) seq=1
    S-->>C: view seq=1
    C->>S: action
    S-->>C: event(s) seq=2
    S-->>C: view seq=2
```

---

## 5. Messages

### 5.1 Enveloppe commune client → serveur

Tout message est un objet JSON avec un champ `type`. Tous les messages client peuvent porter un champ optionnel `id` (chaîne, 1 à 64 caractères, unique par connexion, choisi par le client) :

- recopié tel quel dans le `pong` correspondant (pour `ping`/`pong`),
- recopié dans le message `error` si la requête échoue.

Aucun succès n'est acquitté par un message générique : la réponse est le snapshot résultant (`session`, `room`, `room_left`, `view`) ou l'accusé dédié (`password_reset_requested`, `password_reset`).

### 5.2 Catalogue client → serveur

| `type` | Champs | État requis | Réponse en cas de succès |
|---|---|---|---|
| `hello` | `protocol` (int), `token` (string opt.) | connexion ouverte | `welcome` |
| `register` | `username`, `email`, `password` | non authentifié | `session` |
| `login` | `identifier` (pseudo ou email), `password` | non authentifié | `session` |
| `logout` | — | authentifié, hors room | `session` (`account: null`) |
| `request_password_reset` | `email` | toujours autorisé (authentifié ou non) | `password_reset_requested` |
| `reset_password` | `token`, `new_password` | toujours autorisé (authentifié ou non) | `password_reset` |
| `ping` | `id` opt. | après `hello` | `pong` |
| `pong` | `id` opt. | après `hello` | aucune |
| `create_room` | `rules` (objet partiel opt.) | authentifié, hors room | `room` |
| `join_room` | `code` (string) | authentifié, hors room | `room` diffusé à tous les membres |
| `leave_room` | — | authentifié, dans une room en `LOBBY` | `room_left` au sortant, `room` aux restants |
| `update_room` | `rules` (objet partiel) | hôte, room en `LOBBY` | `room` diffusé |
| `kick_player` | `player_id` (int) | hôte, room en `LOBBY` | `room_left` à l'exclu, `room` aux restants |
| `start_game` | `first_player` (player_id opt.) | hôte, room en `LOBBY` | `room` (IN_GAME), événements, `view` |
| `action` | `action` (string), `args` (objet opt., défaut `{}`) | authentifié, dans une partie | événements, `view` |
| `forfeit` | — | authentifié, dans une partie non terminée, joueur non éliminé | événements, `view` |

### 5.3 Catalogue serveur → client

| `type` | Champs | Quand |
|---|---|---|
| `welcome` | `protocol` (int), `account` (`{username, email}` ou `null`) | Réponse à `hello` |
| `session` | `account` (`{username, email}` ou `null`), `token` (string, absent si non authentifié) | Réponse à `register`/`login`/`logout` |
| `password_reset_requested` | — | Réponse générique à `request_password_reset` |
| `password_reset` | — | Confirmation de `reset_password` |
| `room` | `room` (objet) | Création, join, leave/kick, update, présence, démarrage, fin de partie |
| `room_left` | `reason` (`"left"`, `"kicked"` ou `"room_closed"`) | Sortie volontaire, exclusion ou destruction de la room (TTL) |
| `view` | `seq` (int), `view` (objet) | Après chaque action acceptée, à la connexion/reconnexion dans une partie |
| `event` | `seq` (int), `event` (objet) | Feedback d'une action acceptée |
| `error` | `id` opt., `code`, `message`, `details` opt. | Requête invalide ou refusée |
| `ping` | `id` opt. | Heartbeat serveur |
| `pong` | `id` opt. | Réponse à `ping` |

### 5.4 Format des erreurs

```json
{
  "type": "error",
  "id": "c-42",
  "code": "ILLEGAL_ACTION",
  "message": "StartChallenge n'est pas légal dans l'état ROUND_PREP",
  "details": { "state": "ROUND_PREP" }
}
```

- `code` est **contractuel** et stable ; c'est lui que le client utilise pour sa logique et sa localisation.
- `message` est informatif (destiné au débogage), non contractuel, non localisé.
- `details` est un objet optionnel non contractuel.
- `id` est recopié depuis la requête s'il était présent.
- Après une erreur sur une `action`, le serveur renvoie la `view` courante (même `seq`) au demandeur. Aucune mutation n'a eu lieu.

---

## 6. Lobby et rooms

### 6.1 Modèle de room

```json
{
  "type": "room",
  "room": {
    "code": "K7M2QX",
    "state": "LOBBY",
    "host": 0,
    "players": [
      { "id": 0, "username": "alice", "connected": true },
      { "id": 1, "username": "bob", "connected": true }
    ],
    "rules": {
      "last_chance_disc": false,
      "double_elimination_first_player": "next_after_challenger"
    }
  }
}
```

| Champ | Sémantique |
|---|---|
| `code` | Code de room à 6 caractères, généré par le serveur, insensible à la casse à la saisie. Alphabet : `ABCDEFGHJKLMNPQRSTUVWXYZ23456789` (sans `0/O/1/I`). Unique parmi les rooms actives. |
| `state` | `"LOBBY"` ou `"IN_GAME"`. |
| `host` | `player_id` de l'hôte. |
| `players` | Membres triés par `id` croissant. En `LOBBY`, les `id` sont contigus `0..n-1` dans l'ordre d'arrivée (renumérotés si quelqu'un part). En partie, les `id` sont figés (ordre de table). |
| `players[].connected` | Présence de la connexion authentifiée du compte. Mis à jour et diffusé dans `room` à chaque connexion/déconnexion. |
| `rules` | Configuration complète et effective (voir §6.4). |

### 6.2 Cycle de vie d'une room

- **Création :** `create_room` crée la room en `LOBBY`, l'appelant devient hôte (`id` 0), reçoit le snapshot `room`.
- **Rejoindre :** `join_room` ajoute l'appelant comme dernier siège si la room est en `LOBBY` et compte moins de 6 joueurs ; `room` est diffusé à tous les membres.
- **Départ / exclusion :** en `LOBBY` uniquement. Le sortant reçoit `room_left` ; les restants reçoivent `room`. Si l'hôte part ou se déconnecte en `LOBBY`, l'hôte est transféré au joueur suivant dans l'ordre des sièges (en préférant un joueur connecté). Si la room devient vide, elle est détruite.
- **Démarrage :** `start_game` passe la room en `IN_GAME`, crée la partie avec les règles courantes et l'ordre de table des sièges. Le premier joueur est `first_player` s'il est fourni, sinon tiré au hasard par le serveur.
- **Fin de partie :** quand le moteur atteint `GAME_END`, le serveur envoie les événements et la `view` `GAME_END`, puis repasse la room en `LOBBY` avec les mêmes joueurs, le même hôte et les mêmes règles, et diffuse `room`. Un nouveau `start_game` permet un rematch (nouvelle partie, `seq` de room continuant à croître).
- **Limites :** 3 à 6 joueurs pour `start_game`. Tous les joueurs assis doivent être connectés pour démarrer (`PLAYERS_DISCONNECTED` sinon). En `IN_GAME`, `join_room`, `leave_room`, `update_room` et `kick_player` sont refusés (`ROOM_IN_GAME`) ; pour quitter une partie, on se déconnecte (délai de grâce puis forfait automatique) ou on envoie `forfeit` (élimination immédiate) ; le joueur reste membre de la room comme éliminé (cf. §6.5 et [spec_session.md](spec_session.md) §4).
- **Disponibilité :** rooms et parties vivent en mémoire ; un redémarrage du serveur les détruit (les comptes persistent, cf. [spec_persistance.md](spec_persistance.md)). Une room est détruite après un TTL configurable (défaut 30 min) dès qu'il n'y a plus aucun membre connecté en `LOBBY`, ou plus aucun joueur non éliminé connecté en `IN_GAME` ([spec_session.md](spec_session.md) §2.1).

### 6.3 Opérations détaillées

| Message | Champs | Validation |
|---|---|---|
| `create_room` | `rules` opt. | Appelant hors room ; règles partielles fusionnées avec les défauts |
| `join_room` | `code` | Code normalisé en majuscules ; room existante, en `LOBBY`, non pleine ; appelant hors room |
| `leave_room` | — | Appelant membre ; room en `LOBBY` |
| `update_room` | `rules` | Appelant hôte ; room en `LOBBY` ; fusion partielle validée |
| `kick_player` | `player_id` | Appelant hôte ; room en `LOBBY` ; cible membre et différente de l'hôte |
| `start_game` | `first_player` opt. | Appelant hôte ; room en `LOBBY` ; 3 à 6 joueurs tous connectés ; `first_player` membre s'il est fourni |

### 6.4 `RulesConfig` dans le protocole

```json
{
  "last_chance_disc": false,
  "double_elimination_first_player": "next_after_challenger"
}
```

| Clé | Type | Défaut | Contraintes |
|---|---|---|---|
| `last_chance_disc` | booléen | `false` | — |
| `double_elimination_first_player` | énum | `"next_after_challenger"` | `"next_after_challenger"` (seule valeur acceptée en v1) |

- `create_room` et `update_room` acceptent un objet **partiel** : seules les clés fournies sont modifiées.
- Clé inconnue, type incorrect ou valeur hors contrainte → `INVALID_RULES`.
- **En v1, l'élimination par crâne solitaire est toujours active** : `lone_skull_elimination` n'est pas une clé de `RulesConfig` ; toute tentative de la fournir est rejetée (`INVALID_RULES`). Cela garantit la terminaison des parties sans plafond de manches.
- **Défis remportés** : en v1, `challenges_to_win` n'est pas une clé de `RulesConfig` (toute tentative est rejetée en `INVALID_RULES`) ; il vaut toujours **2**. Le premier défi gagné bascule `mat_flipped` à `true` ; le second défi gagné termine la partie (`challenges_won == 2`). La règle maison `> 2` est retirée.
- **Double élimination** : en v1, seule la valeur `next_after_challenger` est acceptée pour `double_elimination_first_player` ; les valeurs `challenger_designates` et `skull_owner_designates` sont réservées pour une évolution ultérieure (à spécifier dans `spec_moteur.md` §8.3).
- La config effective complète est toujours renvoyée dans `room.rules` ; elle est figée dans la partie au moment de `start_game`.
- Les paramètres de session (délai de grâce, TTL, limites) ne font pas partie de `RulesConfig` ; ils relèvent de [spec_session.md](spec_session.md) §7.

### 6.5 Présence, déconnexion, reconnexion

- Une déconnexion WebSocket ne modifie **jamais** l'état du moteur. Le siège et la partie sont conservés.
- En `LOBBY` : le joueur reste membre avec `connected: false` ; s'il était hôte, le rôle d'hôte est transféré (§6.2). Il peut être exclu par l'hôte (`kick_player`).
- En `IN_GAME` : le joueur reste assis avec `connected: false`. Un **délai de grâce** (défaut 60 s, configurable) démarre ; pendant ce délai la partie attend ses actions. Avant expiration, une reconnexion annule le timer. À l'expiration, le serveur applique le forfait automatique : le joueur est éliminé immédiatement (action moteur `Forfeit`, cf. [spec_session.md](spec_session.md) §3-4). Un joueur non éliminé peut aussi envoyer explicitement `forfeit` à tout moment.
- Les timers de grâce sont suspendus si aucun joueur non éliminé n'est connecté (partie gelée) ; le TTL configurable (défaut 30 min) démarre alors en `IN_GAME` (ou dès qu'aucun membre n'est connecté en `LOBBY`) ([spec_session.md](spec_session.md) §2.1 et §3.3). À l'expiration, les spectateurs éliminés encore connectés reçoivent `room_left` (`room_closed`).
- Reconnexion : le client ouvre une WebSocket, envoie `hello` avec son jeton ; le serveur répond `welcome` (compte), annule le timer de grâce éventuel, diffuse `room` (présence `true`) et, si une partie est en cours, envoie la `view` courante. Le client reconstruit tout depuis ces snapshots.
- Un joueur forfait reste membre de la room comme éliminé ; s'il est connecté, il continue de recevoir les `view` et `event` et peut suivre la fin de partie.
- Aucun événement n'est rejoué ; les animations en cours peuvent reprendre à partir de la `view`.

---

## 7. Partie — vues

### 7.1 Objet `view`

```json
{
  "type": "view",
  "seq": 6,
  "view": {
    "state": "BIDDING",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [1],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 5,
      "challenger": null,
      "target": null,
      "revealed": [],
      "bidding": { "current_bid": 3, "current_bidder": 0, "passed": [2] },
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": ["flower", "skull"],
      "legal_actions": [
        { "action": "Bid", "args": { "k": { "min": 4, "max": 5 } } },
        { "action": "Pass", "args": {} }
      ]
    }
  }
}
```

### 7.2 Champs de premier niveau

| Champ | Type | Sémantique |
|---|---|---|
| `state` | énum | État de la machine (`spec_moteur.md` §3) : `ROUND_PREP`, `PLACE_OR_CHALLENGE`, `BIDDING`, `REVEAL_OWN`, `REVEAL_OTHERS`, `PENALTY`, `LAST_CHANCE_OFFER`, `DESIGNATE_FIRST_PLAYER`, `GAME_END`. |
| `round_number` | int | Numéro de manche courant (commence à 1). |
| `first_player` | player_id | Premier joueur de la manche courante. |
| `expected_actors` | player_id[] | Joueurs dont le moteur attend une action maintenant. Peut être vide (`GAME_END`), contenir plusieurs joueurs (`ROUND_PREP`), ou contenir un joueur éliminé (`DESIGNATE_FIRST_PLAYER`). C'est la **seule** source de vérité pour « à qui de jouer ». |
| `winner` | player_id \| null | Renseigné uniquement en `GAME_END`. |
| `end_reason` | `"challenges_won"` \| `"last_survivor"` \| null | Renseigné uniquement en `GAME_END` ; miroir de `GameEnded.reason` (utile en resync, les événements n'étant pas rejoués). |
| `players` | objet[] | Infos publiques de chaque joueur, triées par `id` croissant. |
| `table` | objet | État public du centre de table (§7.4). |
| `self` | objet | Infos propres au destinataire de la vue (§7.5). |

### 7.3 Joueurs et compteurs

Chaque entrée de `players` :

| Champ | Type | Visibilité | Sémantique |
|---|---|---|---|
| `id` | int | public | Siège / identifiant stable pendant la partie (0..n-1). |
| `username` | string | public | Pseudo du compte. |
| `eliminated` | bool | public | Joueur éliminé. |
| `mat_flipped` | bool | public | Tapis côté Fleur (au moins 1 défi remporté). |
| `challenges_won` | int | public | Défis remportés (0, 1 ou 2) ; `mat_flipped` vaut `true` dès le premier défi gagné ; victoire à 2. |
| `stack_count` | int | public | Nombre de disques actuellement sur le tapis, **faces visibles et cachées comprises**. |
| `hand_count` | int | public | Nombre de disques possédés **hors tapis** (main, ou tas rassemblé pendant `PENALTY`). Public par décision (§8.5 de `spec_moteur.md`). |

**Précisions sur les compteurs :**

- `total_discs_on_mats` dans `table` vaut la somme des `stack_count` des joueurs non éliminés.
- Pendant `REVEAL_OWN` et `REVEAL_OTHERS`, un disque retourné reste compté dans `stack_count` de son propriétaire et figure dans `table.revealed`. Le nombre de disques encore cachés d'un joueur est donc `stack_count - nombre d'entrées de revealed pour ce joueur` ; cette dérivation n'est valable que dans les états `REVEAL_*` (pas pendant `PENALTY`, où le tas du Challenger est rassemblé).
- Pendant `PENALTY`, les disques du Challenger sont rassemblés hors tapis : son `stack_count` vaut `0` et son `hand_count` vaut `penalty.spread_count` (total restant avant défausse).
- En `GAME_END` et `ROUND_PREP`, les disques récupérés sont en main : `stack_count` vaut `0` (sauf premier disque posé en `ROUND_PREP`) et `hand_count` reflète le total restant.

### 7.4 Objet `table`

```json
{
  "total_discs_on_mats": 5,
  "challenger": 1,
  "target": 4,
  "revealed": [
    { "player": 1, "disc": "flower" },
    { "player": 2, "disc": "skull" }
  ],
  "bidding": null,
  "penalty": { "skull_owner": 2, "chooser": 2, "spread_count": 4 },
  "last_chance": { "enabled": true, "status": "available", "holder": null }
}
```

| Champ | Type | Sémantique |
|---|---|---|
| `total_discs_on_mats` | int | Somme des `stack_count` (non éliminés). Borne les enchères ; vaut 0 au début de `ROUND_PREP`, puis augmente au fil des poses initiales. |
| `challenger` | player_id \| null | Challenger de la manche, renseigné dès la fin des enchères et conservé jusqu'à la résolution de `ROUND_END` (`PENALTY`, `LAST_CHANCE_OFFER`, `DESIGNATE_FIRST_PLAYER` inclus). `null` en `ROUND_PREP` / `PLACE_OR_CHALLENGE` / `BIDDING` et en `GAME_END`. |
| `target` | int \| null | Montant du défi retenu, renseigné dès la fin des enchères et conservé jusqu'à la résolution de `ROUND_END`. `null` en `GAME_END`. |
| `revealed` | objet[] | Historique public ordonné des disques retournés pendant la tentative en cours : `{ "player": player_id, "disc": "flower"\|"skull"\|"last_chance" }`. `player` est le propriétaire du disque. Conservé pendant `PENALTY`, `LAST_CHANCE_OFFER` et `DESIGNATE_FIRST_PLAYER` pour l'affichage ; remis à `[]` à la résolution de `ROUND_END` (donc `[]` en `GAME_END` et en `ROUND_PREP`). `revealed_count` = `len(revealed)`. |
| `bidding` | objet \| null | Présent uniquement en `BIDDING` : `{ "current_bid": int, "current_bidder": player_id, "passed": player_id[] }`. `current_bidder` est le détenteur de la plus haute enchère (le lanceur au départ). |
| `penalty` | objet \| null | Présent uniquement en `PENALTY` : `{ "skull_owner": player_id, "chooser": player_id, "spread_count": int }`. `chooser` est l'acteur attendu (propriétaire du crâne ou Challenger). `spread_count` est le nombre de disques étalés du Challenger. |
| `last_chance` | objet | `{ "enabled": bool, "status": "disabled"\|"available"\|"in_use"\|"consumed", "holder": player_id \| null }`. `disabled` si la variante est désactivée ; `available` au centre ; `in_use` détenu par `holder` ; `consumed` retiré du jeu. |

### 7.5 Objet `self`

```json
{
  "player_id": 1,
  "hand": ["flower", "skull"],
  "legal_actions": [
    { "action": "Bid", "args": { "k": { "min": 4, "max": 5 } } },
    { "action": "Pass", "args": {} }
  ]
}
```

| Champ | Type | Sémantique |
|---|---|---|
| `player_id` | player_id | Identifiant du destinataire de la vue. |
| `hand` | string[] | Types des disques que le destinataire a le droit de consulter. Liste non positionnelle (multiset) ; l'ordre n'a aucune sémantique. En règle générale : contenu de sa main. |
| `legal_actions` | objet[] | Actions légales pour **ce** destinataire dans l'état courant (§7.7). Vide si le joueur n'est pas attendu ou n'a aucune action. |

**Cas particuliers de `self.hand` :**

- Pendant `PENALTY` avec crâne **propre** (`chooser == self.player_id`) : `self.hand` contient **tous** les disques rassemblés (main + pile), consultables à ce moment (`spec_moteur.md` §4.7b).
- Pendant `PENALTY` avec crâne **adverse** (`chooser == skull_owner`) et destinataire = Challenger : `self.hand` ne contient que les disques qui étaient dans sa main avant rassemblement ; la pile reste secrète. `hand_count` vaut néanmoins `spread_count` (total rassemblé public).
- Un disque posé sur un tapis n'apparaît **jamais** dans `self.hand`, même pour son propriétaire, tant qu'il est empilé (règle §9 : interdiction de regarder son tapis). Les disques récupérés en main (fin de manche, après pénalité) y figurent de nouveau.
- Un joueur éliminé a `self.hand: []`.

### 7.6 Visibilité des informations

| Information | Visibilité | Où |
|---|---|---|
| État, manche, premier joueur, acteurs attendus, vainqueur | public | `view` |
| Pseudo, élimination, `mat_flipped`, `challenges_won` | public | `players[]` |
| Nombre de disques sur chaque tapis, nombre en main | public | `players[].stack_count`, `hand_count` |
| Montants des enchères, enchérisseur courant, joueurs ayant passé | public | `table.bidding` |
| Challenger, montant du défi, disques retournés (propriétaire + nature) | public | `table.challenger`, `target`, `revealed` |
| Propriétaire du crâne, chooser, nombre de disques étalés | public | `table.penalty` |
| État du disque Dernière chance et son détenteur | public | `table.last_chance` |
| Nature et ordre des piles | **secret total**, même pour le propriétaire | jamais envoyé |
| Contenu de la main d'un joueur | **privé** au propriétaire | `self.hand` (filtré) |
| Nature du disque défaussé en pénalité | **privée au Challenger** | `event` `DiscDiscarded.disc` (filtré) |
| Actions légales | privé au destinataire | `self.legal_actions` |

### 7.7 `legal_actions`

Chaque entrée est un objet `{ "action": "<NomAction>", "args": { ... } }` où `args` décrit les contraintes de chaque argument attendu par l'action :

| Contrainte | Forme | Sémantique |
|---|---|---|
| Choix discret | `{ "enum": [...] }` | Valeur obligatoirement parmi la liste (types de disques, `player_id`s cibles). |
| Entier borné | `{ "min": int, "max": int }` | Entier inclus dans `[min, max]`. |

- Si une action n'a aucun argument, `args` vaut `{}`.
- Une action apparaît une seule fois, avec ses contraintes courantes.
- Pour `PlaceInitialDisc` / `PlaceDisc`, `disc.enum` ne liste que les **types présents dans la main** du joueur (sans doublons).
- Pour `ChooseDiscToDiscard`, `disc.enum` liste les types présents dans le tas rassemblé.
- Pour `RevealOpponentDisc`, `target.enum` liste les adversaires ayant au moins un disque caché sur leur tapis.
- Pour `DesignateFirstPlayer`, `player.enum` liste les joueurs non éliminés.
- `legal_actions` vide signifie « aucune action possible pour l'instant » (ce n'est pas une erreur).

### 7.8 Actions légales par état

| État | `expected_actors` | `legal_actions` pour un acteur attendu | Sections `table` notables |
|---|---|---|---|
| `ROUND_PREP` | Joueurs non éliminés n'ayant pas encore posé | `PlaceInitialDisc` (`disc.enum` = types en main) | `challenger/target/revealed` null/`[]` ; `total_discs_on_mats` = disques déjà posés |
| `PLACE_OR_CHALLENGE` | Le joueur courant (1 seul) | `PlaceDisc` (si main non vide, `disc.enum` = types en main) **et** `StartChallenge` (`n.min = 1`, `n.max = total_discs_on_mats`) | — |
| `BIDDING` | L'enchérisseur courant (1 seul) | `Bid` (`k.min = current_bid + 1`, `k.max = total_discs_on_mats`) et `Pass` | `bidding` |
| `REVEAL_OWN` | Le Challenger (1 seul) | `RevealNextOwnDisc` | `challenger`, `target`, `revealed` |
| `REVEAL_OTHERS` | Le Challenger (1 seul) | `RevealOpponentDisc` (`target.enum` = adversaires avec disque caché) | `challenger`, `target`, `revealed` |
| `PENALTY` (crâne adverse) | Le propriétaire du crâne (1 seul) | `PickDiscToDiscard` (`index.min = 0`, `index.max = spread_count - 1`) | `penalty` (`chooser` = propriétaire) |
| `PENALTY` (crâne propre) | Le Challenger (1 seul) | `ChooseDiscToDiscard` (`disc.enum` = types du tas rassemblé) | `penalty` (`chooser` = Challenger) |
| `LAST_CHANCE_OFFER` | Le Challenger menacé (1 seul) | `TakeLastChance` et `RefuseLastChance` | `last_chance.status = "available"` |
| `DESIGNATE_FIRST_PLAYER` | Le Challenger éliminé (1 seul) | `DesignateFirstPlayer` (`player.enum` = non éliminés) | `penalty` = null |
| `GAME_END` | `[]` | `[]` pour tous | `winner` et `end_reason` renseignés |

### 7.9 Exemples par état

> Chaque exemple ci-dessous est un message `view` complet et valide, conforme à la structure de §7.1.

**`ROUND_PREP` (joueur 1, avant sa pose) :**

```json
{
  "type": "view",
  "seq": 1,
  "view": {
    "state": "ROUND_PREP",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [0, 1, 2],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 4 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 4 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 4 }
    ],
    "table": {
      "total_discs_on_mats": 0,
      "challenger": null,
      "target": null,
      "revealed": [],
      "bidding": null,
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": ["flower", "flower", "flower", "skull"],
      "legal_actions": [
        { "action": "PlaceInitialDisc", "args": { "disc": { "enum": ["flower", "skull"] } } }
      ]
    }
  }
}
```

**`PLACE_OR_CHALLENGE` (joueur 0, main non vide) :**

```json
{
  "type": "view",
  "seq": 4,
  "view": {
    "state": "PLACE_OR_CHALLENGE",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [0],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 3,
      "challenger": null,
      "target": null,
      "revealed": [],
      "bidding": null,
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 0,
      "hand": ["flower", "flower", "skull"],
      "legal_actions": [
        { "action": "PlaceDisc", "args": { "disc": { "enum": ["flower", "skull"] } } },
        { "action": "StartChallenge", "args": { "n": { "min": 1, "max": 3 } } }
      ]
    }
  }
}
```

Si la main est vide, seule `StartChallenge` est proposée.

**`REVEAL_OTHERS` (Challenger 1, cible 4, deux fleurs propres déjà retournées) :**

```json
{
  "type": "view",
  "seq": 9,
  "view": {
    "state": "REVEAL_OTHERS",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [1],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 5,
      "challenger": 1,
      "target": 4,
      "revealed": [
        { "player": 1, "disc": "flower" },
        { "player": 1, "disc": "flower" }
      ],
      "bidding": null,
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": ["flower", "skull"],
      "legal_actions": [
        { "action": "RevealOpponentDisc", "args": { "target": { "enum": [0, 2] } } }
      ]
    }
  }
}
```

**`PENALTY` — crâne adverse (le propriétaire 2 choisit parmi 4 disques étalés du Challenger 1) :**

```json
{
  "type": "view",
  "seq": 12,
  "view": {
    "state": "PENALTY",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [2],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 1 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 4 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 3,
      "challenger": 1,
      "target": 4,
      "revealed": [
        { "player": 1, "disc": "flower" },
        { "player": 1, "disc": "flower" },
        { "player": 2, "disc": "skull" }
      ],
      "bidding": null,
      "penalty": { "skull_owner": 2, "chooser": 2, "spread_count": 4 },
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 2,
      "hand": ["flower", "flower", "skull"],
      "legal_actions": [
        { "action": "PickDiscToDiscard", "args": { "index": { "min": 0, "max": 3 } } }
      ]
    }
  }
}
```

**`PENALTY` — crâne propre (le Challenger 1 choisit en connaissance de cause) :**

```json
{
  "type": "view",
  "seq": 13,
  "view": {
    "state": "PENALTY",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [1],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 3 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 }
    ],
    "table": {
      "total_discs_on_mats": 3,
      "challenger": 1,
      "target": 3,
      "revealed": [
        { "player": 1, "disc": "flower" },
        { "player": 1, "disc": "skull" }
      ],
      "bidding": null,
      "penalty": { "skull_owner": 1, "chooser": 1, "spread_count": 3 },
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": ["flower", "flower", "skull"],
      "legal_actions": [
        { "action": "ChooseDiscToDiscard", "args": { "disc": { "enum": ["flower", "skull"] } } }
      ]
    }
  }
}
```

**`LAST_CHANCE_OFFER` (Challenger 1 à zéro disque, disque disponible) :**

```json
{
  "type": "view",
  "seq": 15,
  "view": {
    "state": "LAST_CHANCE_OFFER",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [1],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 0 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 2,
      "challenger": 1,
      "target": 3,
      "revealed": [
        { "player": 1, "disc": "flower" },
        { "player": 2, "disc": "skull" }
      ],
      "bidding": null,
      "penalty": null,
      "last_chance": { "enabled": true, "status": "available", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": [],
      "legal_actions": [
        { "action": "TakeLastChance", "args": {} },
        { "action": "RefuseLastChance", "args": {} }
      ]
    }
  }
}
```

**`DESIGNATE_FIRST_PLAYER` (Challenger 1 éliminé sur son propre crâne) :**

```json
{
  "type": "view",
  "seq": 17,
  "view": {
    "state": "DESIGNATE_FIRST_PLAYER",
    "round_number": 1,
    "first_player": 0,
    "expected_actors": [1],
    "winner": null,
    "end_reason": null,
    "players": [
      { "id": 0, "username": "alice", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 1, "hand_count": 3 },
      { "id": 1, "username": "bob", "eliminated": true, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 0 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": false, "challenges_won": 0, "stack_count": 2, "hand_count": 2 }
    ],
    "table": {
      "total_discs_on_mats": 3,
      "challenger": 1,
      "target": 2,
      "revealed": [
        { "player": 1, "disc": "flower" },
        { "player": 1, "disc": "skull" }
      ],
      "bidding": null,
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": [],
      "legal_actions": [
        { "action": "DesignateFirstPlayer", "args": { "player": { "enum": [0, 2] } } }
      ]
    }
  }
}
```

**`GAME_END` :**

```json
{
  "type": "view",
  "seq": 37,
  "view": {
    "state": "GAME_END",
    "round_number": 4,
    "first_player": 1,
    "expected_actors": [],
    "winner": 1,
    "end_reason": "challenges_won",
    "players": [
      { "id": 0, "username": "alice", "eliminated": true, "mat_flipped": false, "challenges_won": 0, "stack_count": 0, "hand_count": 0 },
      { "id": 1, "username": "bob", "eliminated": false, "mat_flipped": true, "challenges_won": 2, "stack_count": 0, "hand_count": 2 },
      { "id": 2, "username": "carol", "eliminated": false, "mat_flipped": true, "challenges_won": 1, "stack_count": 0, "hand_count": 3 }
    ],
    "table": {
      "total_discs_on_mats": 0,
      "challenger": null,
      "target": null,
      "revealed": [],
      "bidding": null,
      "penalty": null,
      "last_chance": { "enabled": false, "status": "disabled", "holder": null }
    },
    "self": {
      "player_id": 1,
      "hand": ["flower", "flower"],
      "legal_actions": []
    }
  }
}
```

### 7.10 États transitoires

`GAME_SETUP` et `ROUND_END` sont résolus immédiatement par le moteur (`spec_moteur.md` §4.1, §4.10) : ils n'apparaissent jamais comme `view.state`. Leurs effets sont visibles via les événements (`GameStarted`, `RoundEnded`, `RoundStarted`, `GameEnded`) et l'état résultant de la `view`.

### 7.11 Envoi d'une action

```json
{ "type": "action", "id": "c-42", "action": "StartChallenge", "args": { "n": 3 } }
```

- L'identité de l'acteur est déduite du compte authentifié et de son siège dans la room ; **aucun `player_id` n'est accepté dans l'enveloppe d'action**.
- `args` peut être omis pour les actions sans argument (`Pass`, `RevealNextOwnDisc`, `TakeLastChance`, `RefuseLastChance`).
- Les noms d'action et d'arguments sont ceux de `spec_moteur.md` §6 : `disc`, `n`, `k`, `target`, `index`, `player`.
- Validation serveur, dans l'ordre : authentification → appartenance à une partie (`NOT_IN_GAME`) → partie non terminée (`GAME_OVER`) → action connue (`UNKNOWN_ACTION`) → acteur attendu (`NOT_EXPECTED_ACTOR`) → légalité dans l'état (`ILLEGAL_ACTION`) → arguments (`INVALID_ARGS`).
- Une action n'est **pas idempotente** : le client ne doit pas la rejouer automatiquement après une coupure ou un timeout. En cas de doute, il attend la `view` (reçue à la reconnexion) avant de renvoyer une action.
- Le moteur reste la référence pour la résolution des cas limites (double élimination, crâne solitaire) ; le serveur se contente d'exposer son état et ses événements.

### 7.12 Forfait (`forfeit`)

```json
{ "type": "forfeit", "id": "c-43" }
```

- Message distinct d'une `action`, sans argument : l'acteur est déduit de la session.
- Conditions : authentifié, dans une partie non terminée (`NOT_IN_GAME`, `GAME_OVER`), joueur non éliminé (`ALREADY_ELIMINATED`).
- Effet : le serveur applique l'action transverse `Forfeit` du moteur (`spec_moteur.md` §4.12) ; la transition consomme un `seq`, émet les événements (`PlayerEliminated { reason: "forfeit" }`, puis éventuellement `RoundEnded { result: "aborted" }`, `GameEnded`/`RoundStarted`) et une `view`.
- Le joueur **reste membre de la room** comme éliminé ; s'il est connecté, il continue de recevoir les vues. Il ne peut plus envoyer d'action de jeu (hors action de résolution s'il est acteur attendu).
- Le forfait explicite et l'expiration du délai de grâce produisent exactement le même résultat côté moteur et côté clients ([spec_session.md](spec_session.md) §4).

---

## 8. Événements

### 8.1 Rôle et enveloppe

```json
{
  "type": "event",
  "seq": 7,
  "event": { "kind": "DiscRevealed", "challenger": 1, "owner": 2, "disc": "skull" }
}
```

- Feedback non autoritaire : peut être ignoré ; ne modifie jamais la vérité côté client.
- Tous les événements d'une même action portent le `seq` de la `view` résultante et précèdent cette `view`.
- Filtrage par destinataire : un événement public est envoyé à tous les joueurs connectés de la partie ; un champ privé n'est ajouté que dans la copie du joueur concerné.
- Un client doit ignorer un `kind` inconnu.

### 8.2 Catalogue

| `kind` | Payload | Visibilité | Moment |
|---|---|---|---|
| `GameStarted` | `{ "first_player": player_id }` | public | Démarrage de la partie |
| `RoundStarted` | `{ "round_number": int, "first_player": player_id }` | public | Entrée en `ROUND_PREP` (manche 1 et manches suivantes) |
| `InitialDiscPlaced` | `{ "player": player_id }` | public | `PlaceInitialDisc` accepté |
| `DiscPlaced` | `{ "player": player_id }` | public | `PlaceDisc` accepté |
| `ChallengeStarted` | `{ "player": player_id, "amount": int }` | public | `StartChallenge` accepté |
| `BidPlaced` | `{ "player": player_id, "amount": int }` | public | `Bid` accepté |
| `Passed` | `{ "player": player_id }` | public | `Pass` accepté |
| `BiddingEnded` | `{ "challenger": player_id, "target": int }` | public | Fin des enchères (surenchère max ou tous les autres ont passé) |
| `DiscRevealed` | `{ "challenger": player_id, "owner": player_id, "disc": "flower"\|"skull"\|"last_chance" }` | public | Chaque `RevealNextOwnDisc` / `RevealOpponentDisc` accepté |
| `ChallengeSucceeded` | `{ "challenger": player_id, "target": int }` | public | Pari atteint |
| `ChallengeFailed` | `{ "challenger": player_id, "skull_owner": player_id }` | public | Crâne retourné |
| `DiscDiscarded` | `{ "player": player_id }` + `"disc": "flower"\|"skull"\|"last_chance"` **uniquement dans la copie du Challenger** | public / champ `disc` privé | Défausse de pénalité résolue |
| `PlayerEliminated` | `{ "player": player_id, "reason": "no_discs"\|"lone_skull"\|"forfeit" }` | public | Élimination effective (une seule par joueur) |
| `LastChanceOffered` | `{ "player": player_id }` | public | Entrée en `LAST_CHANCE_OFFER` |
| `LastChanceTaken` | `{ "player": player_id }` | public | `TakeLastChance` accepté |
| `LastChanceRefused` | `{ "player": player_id }` | public | `RefuseLastChance` accepté |
| `FirstPlayerDesignated` | `{ "by": player_id, "player": player_id }` | public | `DesignateFirstPlayer` accepté (`by` = Challenger éliminé) |
| `RoundEnded` | `{ "round_number": int, "result": "challenge_succeeded"\|"challenge_failed"\|"aborted", "next_first_player": player_id \| null }` | public | Résolution de `ROUND_END` ; `result: "aborted"` pour une manche arrêtée par forfait ; `next_first_player` vaut `null` si la partie se termine |
| `GameEnded` | `{ "winner": player_id, "reason": "challenges_won"\|"last_survivor" }` | public | Entrée en `GAME_END` |

**Garanties :**

- `DiscDiscarded` ne contient **jamais** `disc` dans la copie d'un joueur autre que le Challenger (invariant §7.10).
- `InitialDiscPlaced`, `DiscPlaced`, `BidPlaced`, `ChallengeStarted` ne contiennent jamais la nature d'un disque caché.
- La nature d'un disque n'est publique que dans `DiscRevealed` (disque effectivement retourné).
- Les événements `LastChance*`, `PlayerEliminated`, `RoundEnded`, `GameEnded` sont publics.

### 8.3 Séquences typiques d'événements

| Action acceptée | Événements émis (dans l'ordre) | `view.state` résultant |
|---|---|---|
| `start_game` | `GameStarted`, `RoundStarted` | `ROUND_PREP` |
| `PlaceInitialDisc` (pas le dernier) | `InitialDiscPlaced` | `ROUND_PREP` |
| `PlaceInitialDisc` (dernier acteur) | `InitialDiscPlaced` | `PLACE_OR_CHALLENGE` |
| `PlaceDisc` | `DiscPlaced` | `PLACE_OR_CHALLENGE` |
| `StartChallenge` | `ChallengeStarted` | `BIDDING` |
| `Bid` (sous le max) | `BidPlaced` | `BIDDING` |
| `Bid` (égal au max) | `BidPlaced`, `BiddingEnded` | `REVEAL_OWN` |
| `Pass` (pas le dernier) | `Passed` | `BIDDING` |
| `Pass` (dernier autre joueur) | `Passed`, `BiddingEnded` | `REVEAL_OWN` |
| `RevealNextOwnDisc` / `RevealOpponentDisc` (fleur, pari non atteint, suite possible) | `DiscRevealed` | même état `REVEAL_*` (ou `REVEAL_OTHERS` si la pile propre vient d'être épuisée) |
| Révélation atteignant `target` | `DiscRevealed`, `ChallengeSucceeded`, `RoundEnded`, puis `GameEnded` **ou** `RoundStarted` | `GAME_END` ou `ROUND_PREP` |
| Révélation d'un crâne | `DiscRevealed`, `ChallengeFailed`, (`PlayerEliminated` si crâne solitaire d'un adversaire), éventuellement `PlayerEliminated` si le Challenger est éliminé par crâne solitaire | `PENALTY` |
| `PickDiscToDiscard` / `ChooseDiscToDiscard` (Challenger encore ≥ 1 disque) | `DiscDiscarded` (privé `disc` pour le Challenger), `RoundEnded`, puis `GameEnded` **ou** `RoundStarted` | `GAME_END` ou `ROUND_PREP` |
| `PickDiscToDiscard` / `ChooseDiscToDiscard` (Challenger à 0, dernière chance dispo) | `DiscDiscarded` (privé `disc`), `LastChanceOffered` | `LAST_CHANCE_OFFER` |
| `PickDiscToDiscard` / `ChooseDiscToDiscard` (Challenger à 0, pas de dernière chance, crâne adverse) | `DiscDiscarded` (privé `disc`), `PlayerEliminated`, `RoundEnded`, puis `GameEnded` **ou** `RoundStarted` | `GAME_END` ou `ROUND_PREP` |
| `PickDiscToDiscard` / `ChooseDiscToDiscard` (Challenger à 0, pas de dernière chance, crâne propre) | `DiscDiscarded` (privé `disc`), `PlayerEliminated` | `DESIGNATE_FIRST_PLAYER` |
| `TakeLastChance` | `LastChanceTaken`, `RoundEnded`, puis `GameEnded` **ou** `RoundStarted` | `GAME_END` ou `ROUND_PREP` |
| `RefuseLastChance` (crâne adverse) | `LastChanceRefused`, `PlayerEliminated`, `RoundEnded`, puis `GameEnded` **ou** `RoundStarted` | `GAME_END` ou `ROUND_PREP` |
| `RefuseLastChance` (crâne propre) | `LastChanceRefused`, `PlayerEliminated` | `DESIGNATE_FIRST_PLAYER` |
| `DesignateFirstPlayer` | `FirstPlayerDesignated`, `RoundEnded`, puis `GameEnded` **ou** `RoundStarted` | `GAME_END` ou `ROUND_PREP` |
| `forfeit` (manche encore jouable) | `PlayerEliminated` (`reason: "forfeit"`), éventuellement `BiddingEnded` | même état (ou `REVEAL_OWN` si les enchères se terminent) |
| `forfeit` (manche bloquante, ≥ 2 survivants) | `PlayerEliminated` (`reason: "forfeit"`), `RoundEnded` (`result: "aborted"`), `RoundStarted` | `ROUND_PREP` |
| `forfeit` (dernier survivant) | `PlayerEliminated` (`reason: "forfeit"`), `RoundEnded` (`result: "aborted"`, `next_first_player: null`), `GameEnded` (`reason: "last_survivor"`) | `GAME_END` |

> Les combinaisons exactes d'éliminations simultanées (double élimination, crâne solitaire) suivent `spec_moteur.md` §4.7, §5.4 et §8.3 ; les règles détaillées du forfait suivent `spec_moteur.md` §4.12. La table ci-dessus donne les enchaînements nominaux.

---

## 9. Codes d'erreur

### 9.1 Catalogue

| Code | Catégorie | Signification |
|---|---|---|
| `PROTOCOL_ERROR` | protocole | JSON invalide, `type` inconnu, champ requis manquant, second `hello`, frame binaire |
| `HELLO_REQUIRED` | protocole | Message reçu avant `hello` (fermeture `1008` ensuite) |
| `UNSUPPORTED_PROTOCOL` | protocole | `hello.protocol` différent de la version serveur (fermeture `4001` ensuite) |
| `MESSAGE_TOO_LARGE` | protocole | Message au-delà de la taille max (fermeture `1009`) |
| `NOT_AUTHENTICATED` | compte | Message nécessitant un compte authentifié |
| `ALREADY_AUTHENTICATED` | compte | `register`/`login` sur une connexion déjà authentifiée |
| `INVALID_USERNAME` | compte | Pseudo non conforme |
| `INVALID_PASSWORD` | compte | Mot de passe non conforme (inscription ou réinitialisation) |
| `USERNAME_TAKEN` | compte | Pseudo déjà utilisé |
| `INVALID_EMAIL` | compte | Email absent ou format invalide |
| `EMAIL_TAKEN` | compte | Email déjà utilisé |
| `INVALID_CREDENTIALS` | compte | Échec de `login` (identifiant inconnu ou mot de passe faux) |
| `INVALID_RESET_TOKEN` | compte | Jeton de réinitialisation inconnu, utilisé, révoqué ou expiré |
| `IN_ROOM` | compte | `logout` refusé car le compte est dans une room |
| `ALREADY_IN_ROOM` | lobby | `create_room`/`join_room` alors que le compte est déjà dans une room |
| `ROOM_NOT_FOUND` | lobby | Code de room inconnu |
| `ROOM_FULL` | lobby | Room déjà à 6 joueurs |
| `ROOM_IN_GAME` | lobby | Opération de lobby refusée pendant une partie |
| `NOT_IN_ROOM` | lobby | Opération nécessitant d'être dans une room |
| `NOT_HOST` | lobby | Opération réservée à l'hôte |
| `INVALID_RULES` | lobby | Clé inconnue, type incorrect ou valeur hors contrainte dans `rules` |
| `NOT_ENOUGH_PLAYERS` | lobby | `start_game` avec moins de 3 joueurs |
| `PLAYERS_DISCONNECTED` | lobby | `start_game` avec au moins un joueur assis déconnecté |
| `INVALID_ARGS` | jeu | Argument manquant, type incorrect, hors `enum`/`min`/`max`, ou cible invalide |
| `NOT_IN_GAME` | jeu | `action` reçue hors partie |
| `UNKNOWN_ACTION` | jeu | Nom d'action inconnu |
| `NOT_EXPECTED_ACTOR` | jeu | L'acteur de la session n'est pas dans `expected_actors` |
| `ILLEGAL_ACTION` | jeu | Action non légale dans l'état courant |
| `GAME_OVER` | jeu | Action ou `forfeit` reçu alors que la partie est en `GAME_END` |
| `ALREADY_ELIMINATED` | jeu | `forfeit` envoyé par un joueur déjà éliminé |
| `RATE_LIMITED` | serveur | Trop de requêtes ou d'échecs d'authentification |
| `SERVER_BUSY` | serveur | Limite serveur atteinte (ex. `max_rooms`) ou serveur en cours d'arrêt |
| `INTERNAL_ERROR` | serveur | Erreur interne inattendue (aucune mutation garantie) |

### 9.2 Règles d'utilisation

- Le client se base sur `code` (jamais sur `message`) pour choisir son comportement et son texte localisé.
- Les erreurs de protocole graves (`HELLO_REQUIRED`, `UNSUPPORTED_PROTOCOL`, `MESSAGE_TOO_LARGE`, JSON invalide répété) sont suivies d'une fermeture WebSocket.
- Une erreur sur une `action` ou un `forfeit` est suivie de l'envoi de la `view` courante (même `seq`), sans mutation.
- Une erreur n'émet aucun événement et ne consomme aucun `seq`.

---

## 10. Sécurité

- **TLS obligatoire** en production ; `ws://` réservé au développement local.
- **Mots de passe** : jamais stockés en clair, jamais logués ; hachage Argon2id au format PHC ([spec_persistance.md](spec_persistance.md) §4).
- **Jetons** : opaques, aléatoires (≥ 256 bits), jamais dans l'URL, jamais logués ; stockés hachés côté serveur ; validité 30 jours glissants, révocables via `logout` ou réinitialisation ; une nouvelle connexion avec le même jeton remplace l'ancienne (`4002`).
- **Validation stricte** : toutes les entrées (JSON, champs, arguments d'action, règles, codes de room) sont validées côté serveur ; aucune confiance dans un identifiant de joueur fourni par le client.
- **Rate limiting** : limiter les tentatives `register`/`login`, les demandes `request_password_reset` et la fréquence des messages par connexion (`RATE_LIMITED`) ; valeurs configurables.
- **Origine** : le serveur peut restreindre les `Origin` autorisées pour les clients navigateur ; les clients natifs Godot ne sont pas concernés.
- **Logs** : ne jamais journaliser les mots de passe, jetons, ni le contenu des mains privées au-delà de ce que le moteur reçoit déjà ; les événements privés (`DiscDiscarded.disc`) ne sont envoyés qu'au Challenger.

---

## 11. Hors périmètre et points ouverts

- **Timeouts, forfait, joueur absent, cycle de room, TTL** : couverts par [spec_session.md](spec_session.md).
- **Parties sans fin** : sans objet en v1, `lone_skull_elimination` n'est pas configurable (règle du crâne solitaire toujours active, `spec_moteur.md` §8.4).
- **Persistance** : comptes, jetons, réinitialisation de mot de passe, SQLite, SMTP → couverts par [spec_persistance.md](spec_persistance.md). Rooms et parties sont en mémoire en v1 ; historique et statistiques hors v1.
- **Vérification d'email** : non implémentée en v1 ; l'email est requis mais non vérifié (connexion et réinitialisation).
- **Lobby avancé** : matchmaking, liste publique des rooms, amis, invitations → spec ultérieure.
- **Spectateurs, replays, bots/IA** : non couverts.
- **Encodage binaire / MessagePack** : évolution possible de transport sans changer le modèle de messages.
- **Limites serveur** : nombre de connexions par compte, taille/nombre de rooms, quotas → configuration serveur ([spec_session.md](spec_session.md) §7).
- **Localisation** : les `message` d'erreur sont non contractuels ; la traduction côté client se fait par `code`.
