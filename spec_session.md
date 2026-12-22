# Spec — Session serveur skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** comportement serveur hors machine à états et hors format réseau : cycle de vie des rooms/parties, présence, délai de grâce, forfait, concurrence, arrêt propre, limites et configuration.
> **Références :** [spec_archi.md](spec_archi.md) · [spec_moteur.md](spec_moteur.md) · [spec_protocole.md](spec_protocole.md) · [regles_skull.md](regles_skull.md)

**Décisions structurantes actées :**

- Déconnexion en partie : **délai de grâce de 60 s** (configurable), puis forfait automatique.
- Forfait (déconnexion expirée ou message explicite `forfeit`) : **élimination immédiate** ; la manche continue si elle reste jouable, sinon elle s'arrête sans résultat de défi.
- Le joueur forfait **reste membre** de la room comme éliminé ; il suit la partie s'il est connecté.
- Room inactive (aucun non-éliminé connecté en `IN_GAME`, aucun membre connecté en `LOBBY`) : **TTL de 30 min** (configurable), puis destruction.
- `lone_skull_elimination=false` **interdit en v1** : la règle du crâne solitaire est toujours active, donc pas de partie sans fin ni de plafond de manches.
- Une room = **un acteur sérialisé** ; toutes ses opérations passent par une file unique.

---

## 1. Principes

### 1.1 Le serveur orchestre, le moteur décide

- Le moteur (`spec_moteur.md`) reste la seule autorité sur l'état du jeu et les transitions.
- La session ne modifie jamais l'état du jeu directement : toute mutation de partie passe par une action du moteur (`action`, `Forfeit`, `DesignateFirstPlayer`, etc.).
- La session gère ce que le moteur ignore : connexions, timers, rooms, présence, arrêt du serveur.

### 1.2 Une room = un acteur

- Chaque room possède une file de messages traitée séquentiellement par un seul acteur (goroutine).
- Actions de jeu, `forfeit`, connexions/déconnexions, expirations de timers et opérations de lobby sont toutes sérialisées dans cette file.
- Conséquence : pas de course entre un timer de grâce et une reconnexion, pas de `seq` incohérent, pas de mutation concurrente du moteur.
- Les opérations de salle d'attente (création, join, leave, kick, update, conditions de `start_game`) sont implémentées dans le paquet séparé `lobby` ([spec_archi.md](spec_archi.md) §3) ; `session` orchestre l'acteur de room, la partie et les timers.

### 1.3 État en mémoire

- Rooms, parties, timers et présence vivent en mémoire ; un redémarrage du serveur les détruit.
- Comptes et jetons sont persistés ([spec_persistance.md](spec_persistance.md)) et survivent au redémarrage.
- Une seule connexion active par compte : une nouvelle connexion avec un jeton valide remplace l'ancienne (`4002`, cf. `spec_protocole.md` §4.3).

---

## 2. Cycle de vie d'une room

```mermaid
stateDiagram-v2
    [*] --> LOBBY : create_room
    LOBBY --> LOBBY : join / leave / kick / update
    LOBBY --> IN_GAME : start_game
    IN_GAME --> LOBBY : GAME_END (rematch possible)
    LOBBY --> [*] : vide / TTL / arrêt serveur
    IN_GAME --> [*] : TTL / arrêt serveur
```

| Étape | Comportement |
|---|---|
| **Création** | `create_room` par un compte authentifié hors room ; la room démarre en `LOBBY` ; l'appelant est hôte (`id` 0). Refus si `max_rooms` atteint (`SERVER_BUSY`). |
| **Lobby** | Join, leave, kick, update des règles, présence : cf. `spec_protocole.md` §6. Les `id` sont contigus `0..n-1` dans l'ordre d'arrivée et renumérotés au départ d'un joueur. |
| **Démarrage** | `start_game` exige l'hôte, 3 à 6 joueurs, tous connectés. La room passe en `IN_GAME` ; `seq` de room démarre à 1 pour la vue initiale. |
| **Fin de partie** | À `GAME_END`, le serveur diffuse les événements et la `view` finale, puis repasse la room en `LOBBY` (mêmes joueurs, mêmes règles, même hôte s'il est toujours là) et diffuse `room`. Un `start_game` permet un rematch. |
| **Destruction** | Dernier joueur parti en `LOBBY`, TTL expiré, ou arrêt du serveur. Tous les timers en cours sont annulés. |

### 2.1 TTL d'inactivité

- Un timer TTL (défaut **30 minutes**, configurable via `room_idle_ttl_ms`) démarre :
  - en `LOBBY`, dès qu'aucun **membre** n'est connecté ;
  - en `IN_GAME`, dès qu'aucun **joueur non éliminé** n'est connecté (les spectateurs éliminés connectés ne maintiennent pas la room en vie).
- La reconnexion d'un membre en `LOBBY`, ou d'un joueur non éliminé en `IN_GAME`, annule le timer ; une nouvelle déconnexion qui remplit à nouveau la condition le redémarre.
- À l'expiration : la room et la partie sont détruites, tous les timers associés sont annulés. Si des membres sont encore connectés (uniquement des spectateurs éliminés en `IN_GAME`), le serveur leur envoie `room_left` avec `reason: "room_closed"` avant la destruction. Sinon, aucun message n'est envoyé. Les comptes restent libres de créer/rejoindre une autre room.
- Si la room est vide par départ explicite du dernier membre en `LOBBY`, elle est détruite immédiatement (sans attendre le TTL), conformément à `spec_protocole.md` §6.2.

### 2.2 Transfert d'hôte

- En `LOBBY`, si l'hôte se déconnecte ou quitte : transfert au joueur suivant dans l'ordre des sièges, en préférant un joueur connecté (`spec_protocole.md` §6.2).
- À la fin d'une partie, quand la room repasse en `LOBBY` : si l'hôte est déconnecté, le même transfert s'applique immédiatement.

---

## 3. Présence, déconnexion, délai de grâce

### 3.1 En `LOBBY`

- Une déconnexion ne déclenche **aucun timer de grâce** : le joueur reste membre avec `connected: false`.
- L'hôte est transféré si nécessaire ; le joueur peut être exclu par l'hôte (`kick_player`).
- Si plus aucun membre n'est connecté, le TTL de room (§2.1) s'applique.

### 3.2 En `IN_GAME`

Une déconnexion ne modifie jamais l'état du moteur : le siège est conservé et la partie attend.

**Qui a un timer de grâce ?**

| Situation du joueur déconnecté | Timer de grâce |
|---|---|
| Non éliminé (qu'il soit ou non acteur attendu) | Oui — 60 s par défaut |
| Éliminé et acteur attendu (`DESIGNATE_FIRST_PLAYER`, ou chooser éliminé en `PENALTY`) | Oui — 60 s par défaut |
| Éliminé et non acteur attendu | Non (simple observateur absent) |

**Déroulement :**

1. À la déconnexion, le serveur marque `connected: false`, diffuse `room`, et démarre un timer de grâce (`disconnect_grace_ms`, défaut **60 000 ms**). Ce timer est immédiatement suspendu si aucun joueur non éliminé n'est connecté (§3.3).
2. Pendant le délai, la partie **attend** le joueur : aucune action n'est jouée à sa place, aucun autre joueur n'est pénalisé.
3. Si le joueur se reconnecte avant expiration : le timer est annulé, `room` est rediffusé (`connected: true`), puis `view` courante est envoyée. La partie reprend normalement.
4. À l'expiration :
   - joueur non éliminé → **forfait** (action moteur `Forfeit`, cf. §4) ;
   - joueur éliminé acteur attendu → le serveur applique l'action par défaut décrite ci-dessous.
5. Si le joueur se reconnecte **après** expiration : le forfait a déjà été appliqué ; il rejoint la room comme membre éliminé et reçoit `room` + `view`.

**Actions par défaut pour un acteur attendu déjà éliminé :**

| État | Action par défaut |
|---|---|
| `DESIGNATE_FIRST_PLAYER` | `DesignateFirstPlayer(suivant non éliminé dans le sens horaire après le joueur absent)` |
| `PENALTY` (chooser éliminé par crâne solitaire) | `PickDiscToDiscard(0)` (choix aveugle ; équivalent à un tirage aléatoire, cf. `spec_moteur.md` §4.7a) |

### 3.3 Suspension des timers de grâce

- Les timers de grâce ne s'appliquent que s'il reste **au moins un joueur non éliminé connecté** dans la room.
- Si tous les joueurs non éliminés sont déconnectés, la partie est **gelée** et les timers de grâce sont suspendus (aucun forfait n'est appliqué). Ils reprennent dès qu'un joueur non éliminé se reconnecte.
- Le TTL de room (§2.1) démarre dans les mêmes conditions en `IN_GAME` : dès qu'il n'y a plus aucun **joueur non éliminé** connecté (même si des spectateurs éliminés restent connectés). En `LOBBY`, il démarre quand plus aucun membre n'est connecté. À l'expiration, les spectateurs éliminés encore connectés reçoivent `room_left` (`room_closed`).
- Si la room est détruite par TTL avant toute reprise, aucun forfait n'est nécessaire.

Cette règle évite qu'une coupure générale (serveur réseau, panne Wi-Fi) n'élimine tout le monde et ne laisse une partie sans vainqueur.

### 3.4 Course timer / reconnexion

- Tout passe par la file de la room : si le message de reconnexion est traité avant l'expiration du timer, le timer est annulé ; s'il est traité après, le forfait est déjà appliqué.
- Implémentation : chaque joueur porte une génération de déconnexion (`disconnect_epoch`) incrémentée à chaque déconnexion/reconnexion ; un timer ne s'applique que si sa génération correspond à la génération courante.

### 3.5 Diagramme

```mermaid
sequenceDiagram
    participant J as Joueur
    participant S as Room (acteur)
    J--xS: WebSocket fermée
    S->>S: connected=false, diffuse room, démarre timer 60 s
    alt reconnexion < 60 s
        J->>S: hello(token)
        S->>S: annule timer (epoch)
        S-->>J: welcome, room, view
    else expiration du délai
        S->>S: action moteur Forfeit(joueur)
        S-->>S: événements + views filtrées
    end
```

### 3.6 Aucun timeout de tour (limite v1)

- En v1, le serveur n'impose **aucun délai de tour** : un joueur connecté mais inactif peut laisser la partie en attente indéfiniment, dans n'importe quel état attendant une action (`ROUND_PREP`, `BIDDING`, `REVEAL_*`, `PENALTY`, etc.).
- Le délai de grâce (§3.2) ne s'applique **qu'à la déconnexion** ; il ne mesure pas l'inactivité d'un joueur connecté.
- Évolution possible (hors v1) : timer configurable par état avec action par défaut (ex. `Pass` en `BIDDING`, `RefuseLastChance` en `LAST_CHANCE_OFFER`) ou mise en pause/forfait ; ce comportement devra alors être spécifié ici et, si nécessaire, dans `spec_moteur.md`.

---

## 4. Forfait

### 4.1 Déclencheurs

| Déclencheur | Condition | Effet |
|---|---|---|
| Message `forfeit` | Joueur authentifié, en `IN_GAME`, non éliminé, partie non terminée | Action moteur `Forfeit` |
| Expiration du délai de grâce | Joueur déconnecté non éliminé (ou acteur attendu éliminé → action par défaut §3.2) | Action moteur `Forfeit` (ou action par défaut) |

- `forfeit` est un message client → serveur distinct d'une `action` : il ne porte aucun argument et l'acteur est déduit de la session.
- Si le joueur est déjà éliminé → `ALREADY_ELIMINATED`. Hors partie → `NOT_IN_GAME`. Partie terminée → `GAME_OVER`.
- Le forfait explicite et le forfait par expiration produisent exactement le même résultat côté moteur et côté clients.

### 4.2 Sémantique moteur

L'action transverse `Forfeit` est spécifiée dans [spec_moteur.md](spec_moteur.md) §4.12. Résumé :

1. Le joueur est **éliminé immédiatement** ; sa main et sa pile sont retirées du jeu ; événement `PlayerEliminated { player, reason: "forfeit" }`.
2. S'il ne reste qu'un joueur non éliminé → `GAME_END` (`winner` = dernier survivant, raison `last_survivor`).
3. Sinon, la manche continue si c'est encore jouable. Elle **s'arrête sans résultat de défi** (`RoundEnded { result: "aborted" }`) si :
   - le forfaitaire était le **Challenger** (`current_bidder` en `BIDDING`, ou en `REVEAL_OWN`, `REVEAL_OTHERS`, `PENALTY`, `LAST_CHANCE_OFFER`) ;
   - le forfaitaire était le **chooser** en `PENALTY` ;
   - le forfaitaire détenait la **plus haute enchère** (`current_bidder`) en `BIDDING` ;
   - après retrait de ses disques, le pari devient **impossible** (`target > total_discs_on_mats`, ou plus aucun adversaire n'a de disque caché en `REVEAL_OTHERS`).
4. En cas d'arrêt de manche : `RoundEnded { result: "aborted", next_first_player }`, puis `GAME_END` s'il ne reste qu'un survivant, sinon `ROUND_PREP` pour la manche suivante. `next_first_player` est le `first_player` courant s'il n'est pas éliminé, sinon le suivant non éliminé dans le sens horaire.
5. Si la manche continue, l'état courant est mis à jour selon la table §4.12 de `spec_moteur.md` (acteurs attendus, joueur courant, enchères, cibles).

### 4.3 Effet sur la room et les clients

- Le joueur forfaitaire **reste membre de la room**, avec le statut éliminé visible dans la `view` (`players[].eliminated = true`, `self.hand = []`, `self.legal_actions = []`).
- S'il est connecté, il continue de recevoir les `view` et les `event` ; il peut suivre la fin de partie.
- Il ne peut plus envoyer d'actions de jeu, sauf s'il est acteur attendu d'une dernière action de résolution (`DesignateFirstPlayer` en `DESIGNATE_FIRST_PLAYER`, ou `PickDiscToDiscard`/`ChooseDiscToDiscard` s'il est chooser en `PENALTY`).
- À la fin de la partie, la room repasse en `LOBBY` avec tous ses membres, y compris les éliminés/forfaits ; il peut alors `leave_room`, ou rester pour un rematch.
- Une déconnexion **après** forfait ne déclenche aucun timer de grâce (le joueur est déjà éliminé).
- Les messages envoyés par un joueur éliminé (hors `DesignateFirstPlayer`/`PickDiscToDiscard`/`ChooseDiscToDiscard` s'il est acteur attendu) sont rejetés comme dans `spec_moteur.md` (`NOT_EXPECTED_ACTOR` ou `ILLEGAL_ACTION`).

### 4.4 Séquence côté protocole

- Le message `forfeit` accepté consomme un `seq` comme une action de jeu : événements puis `view`, dans l'ordre défini par `spec_protocole.md` §3.3.
- Aucun événement `room` n'est envoyé pour le forfait lui-même (le joueur reste membre et sa présence ne change pas), sauf si la partie se termine et que la room repasse en `LOBBY` (diffusion `room`).
- Si le forfait est causé par une déconnexion, la présence `connected: false` a déjà été diffusée dans `room` au moment de la déconnexion.

---

## 5. Concurrence et ordre des opérations

### 5.1 Modèle d'acteur par room

- Chaque room a une boîte aux lettres (channel) et une unique goroutine qui traite les messages un par un.
- Les opérations suivantes passent par cette boîte :
  - messages clients (`action`, `forfeit`, opérations de lobby) ;
  - événements de connexion/déconnexion des membres ;
  - expirations de timers de grâce et de TTL ;
  - ordres internes du serveur (arrêt, transfert d'hôte).
- Aucun autre composant ne lit ni ne modifie l'état de la room (moteur, `seq`, timers, présence) directement.

### 5.2 Registre global

- Un registre protégé par mutex associe :
  - `room_code` → acteur de room ;
  - `account_id` → room courante (et siège).
- Le registre ne fait que router : il ne contient aucun état de jeu.
- La création d'une room réserve un code unique (algorithme de génération avec nouvelle tentative en cas de collision, cf. `spec_protocole.md` §6.1) et vérifie `max_rooms`.

### 5.3 Traitement d'une action de jeu

Dans l'acteur de la room :

1. vérifier l'authentification, l'appartenance et l'état de la partie ;
2. appeler le moteur avec l'action (ou `Forfeit`) ;
3. en cas de rejet : envoyer `error` puis la `view` courante (même `seq`) au demandeur ;
4. en cas d'acceptation :
   - incrémenter `seq` ;
   - produire la liste d'événements et les vues filtrées par joueur ;
   - envoyer à chaque joueur connecté ses événements puis sa `view`, dans l'ordre ;
   - si l'état résultant est `GAME_END` : diffuser la `view` `GAME_END`, puis repasser la room en `LOBBY` et diffuser `room` ;
5. mettre à jour les timers éventuels (annulation des timers de grâce à la fin de partie, etc.).

### 5.4 Traitement d'une déconnexion

1. marquer le membre `connected: false` ;
2. diffuser `room` aux membres connectés ;
3. si la room n'a plus aucun joueur non éliminé connecté en `IN_GAME` (ou plus aucun membre connecté en `LOBBY`) : démarrer/réarmer le timer TTL ;
4. si `IN_GAME` et le joueur remplit les conditions de §3.2 : démarrer le timer de grâce avec l'epoch courante ;
5. si le joueur était le dernier joueur non éliminé connecté : suspendre les timers de grâce des autres joueurs déconnectés (§3.3).

### 5.5 Traitement d'une reconnexion

1. annuler le timer de grâce du joueur (incrément de l'epoch) ;
2. marquer le membre `connected: true` ;
3. annuler le timer TTL de la room s'il était actif et que la reconnexion concerne un joueur non éliminé en `IN_GAME` ou un membre en `LOBBY` ;
4. diffuser `room` aux membres connectés ;
5. envoyer au joueur `welcome` (via le protocole), puis `room`, puis la `view` courante s'il y a une partie en cours ;
6. reprendre les timers de grâce suspendus des autres joueurs déconnectés si un joueur non éliminé est de nouveau connecté.

### 5.6 Révocation de sessions (réinitialisation de mot de passe)

- Lors d'un `reset_password` réussi, le serveur ferme immédiatement toutes les **autres** connexions WebSocket actives du compte avec le code `4003` (`SESSION_REVOKED`) ([spec_persistance.md](spec_persistance.md) §6.4).
- La connexion qui a envoyé `reset_password` (authentifiée ou non) n'est pas fermée. Si elle était authentifiée :
  - son authentification est réinitialisée (`session { account: null }` après `password_reset`) ;
  - si elle était membre d'une room ou d'une partie, elle en est détachée et traitée comme une déconnexion normale (présence `false`, timer de grâce éventuel) ; l'appartenance du compte à la room est conservée.
- Si le compte était dans une room ou une partie, la fermeture des autres connexions déclenche le flux normal de déconnexion : présence `false`, timer de grâce éventuel, etc. (§3). L'appartenance à la room est conservée ; le joueur pourra se reconnecter après `login` avec un nouveau jeton.
- Aucun événement de jeu n'est émis par cette révocation : seule la fermeture WebSocket `4003` est observée par le client (et la mise à jour de présence `room` pour la room concernée).

---

## 6. Arrêt propre et redémarrage

### 6.1 Arrêt propre

À la réception de `SIGINT` ou `SIGTERM` :

1. arrêter d'accepter de nouvelles connexions WebSocket ;
2. refuser les nouvelles requêtes avec `error` (`SERVER_BUSY` ou fermeture `1001` selon le cas) ;
3. laisser les opérations en cours dans les acteurs de room se terminer (drain borné par `graceful_shutdown_timeout_ms`, défaut 5 s) ;
4. annuler tous les timers ;
5. fermer toutes les WebSockets avec le code `1001` (raison `"server shutting down"`) ;
6. vider les tampons d'écriture et quitter.

- Aucune room n'est persistée : l'arrêt détruit toutes les parties et tous les lobbies en mémoire.
- Les comptes et jetons persistent ([spec_persistance.md](spec_persistance.md)) ; les clients pourront se reconnecter avec leur jeton après redémarrage.

### 6.2 Redémarrage

- Les clients rouvrent la WebSocket, envoient `hello` avec leur jeton, reçoivent `welcome` avec leur compte.
- Aucune room n'existe plus : le compte n'est plus membre d'aucune room. Le client reçoit `welcome` sans `room` ni `view`.
- Le client doit créer ou rejoindre une nouvelle room. Une éventuelle partie interrompue est perdue (non reprise).
- Le serveur peut refuser temporairement les connexions pendant le démarrage ; les clients appliquent un backoff (détail client, hors cette spec).

---

## 7. Limites et configuration serveur

Toutes les valeurs sont des défauts configurables côté serveur (fichier de config/env), pas des constantes du protocole.

| Paramètre | Défaut | Rôle |
|---|---|---|
| `disconnect_grace_ms` | `60000` (60 s) | Délai avant forfait automatique d'un joueur déconnecté en partie (§3.2). |
| `room_idle_ttl_ms` | `1800000` (30 min) | Durée de vie d'une room sans joueur non éliminé connecté en `IN_GAME`, ou sans membre connecté en `LOBBY` (§2.1). |
| `max_rooms` | `500` | Nombre maximal de rooms simultanées ; au-delà, `create_room` renvoie `SERVER_BUSY`. |
| `max_players_per_room` | `6` | Capacité fixe d'une room (règles du jeu : 3 à 6 joueurs). |
| `max_connections_per_account` | `1` | Une nouvelle connexion authentifiée remplace l'ancienne (`4002`). |
| `message_rate_limit` | `20` messages/s, burst `40` | Limite par connexion ; au-delà, `RATE_LIMITED`. |
| `auth_rate_limit` | `5` échecs/min par couple (IP, identifiant) | Protection contre le bruteforce et l'abus de demandes de réinitialisation ; au-delà, `RATE_LIMITED`. |
| `heartbeat_interval_ms` | `20000` | Période de `ping` (cf. `spec_protocole.md` §2.3). |
| `heartbeat_timeout_ms` | `60000` | Inactivité maximale avant fermeture. |
| `max_message_bytes` | `16384` | Taille maximale d'un message (cf. `spec_protocole.md` §2.1). |
| `graceful_shutdown_timeout_ms` | `5000` | Drain maximal à l'arrêt (§6.1). |

**Précisions :**

- `lone_skull_elimination` n'est pas configurable en v1 : la règle du crâne solitaire est toujours active, ce qui garantit la terminaison des parties sans plafond de manches (`spec_protocole.md` §6.4).
- `last_chance_disc` et `double_elimination_first_player` restent des règles de jeu (`RulesConfig`), figées au démarrage de la partie ; `challenges_to_win` est fixé à 2 en v1.
- Les limites de débit s'appliquent par connexion ; une connexion fermée libère ses compteurs.
- Les compteurs et timers sont locaux au serveur ; en cas de déploiement multi-instance, les rooms devraient être routées de façon sticky (hors v1).

---

## 8. Récapitulatif des cas limites

| Situation | Comportement |
|---|---|
| Déconnexion en `LOBBY` | Pas de timer de grâce ; membre conservé `connected: false` ; transfert d'hôte si nécessaire ; TTL si plus personne. |
| Déconnexion en `IN_GAME`, joueur non éliminé | Timer de grâce 60 s ; la partie attend ; reconnexion avant expiration = reprise ; expiration = forfait. |
| Déconnexion en `IN_GAME`, joueur éliminé non attendu | Aucun timer ; simple observateur absent. |
| Déconnexion en `IN_GAME`, acteur attendu déjà éliminé | Timer de grâce ; à l'expiration, action par défaut (`DesignateFirstPlayer` suivant / `PickDiscToDiscard(0)`). |
| Tous les joueurs non éliminés déconnectés | Timers de grâce suspendus, partie gelée ; le TTL démarre (aucun non-éliminé connecté, même si des spectateurs éliminés restent connectés) ; reprise à la reconnexion d'un non-éliminé ; à l'expiration, room détruite et spectateurs connectés reçoivent `room_left` (`room_closed`). |
| Reconnexion pendant le délai de grâce | Timer annulé ; `room` + `view` renvoyés ; jeu normal. |
| Reconnexion après expiration | Forfait déjà appliqué ; le joueur revient en éliminé et reçoit `room` + `view`. |
| `forfeit` explicite en partie | Même traitement que l'expiration du délai ; le joueur reste membre éliminé. |
| `reset_password` pendant une partie | Toutes les sessions du compte sont révoquées ; les **autres** WebSockets actives du compte sont fermées `4003` (la connexion de reset reste ouverte ; si elle était authentifiée, son authentification est réinitialisée et elle est détachée de sa room et traitée comme une déconnexion) ; la fermeture déclenche le flux de déconnexion/grâce ; l'appartenance à la room est conservée. |
| `forfeit` par un joueur déjà éliminé | `ALREADY_ELIMINATED`. |
| `forfeit` en `LOBBY` | `NOT_IN_GAME` (utiliser `leave_room`). |
| Forfait alors qu'il ne reste qu'un autre joueur | `GAME_END` immédiat, l'autre joueur vainqueur (`last_survivor`). |
| Forfait du Challenger / chooser / plus haute enchère / pari devenu impossible | Manche arrêtée sans résultat (`RoundEnded.result = "aborted"`), puis manche suivante ou fin de partie. |
| Forfait d'un joueur non impliqué dans une manche jouable | La manche continue ; ses disques sont retirés ; les références (`first_player`, acteurs, enchères, cibles) sont mises à jour. |
| Dernier membre quitte le `LOBBY` explicitement | Room détruite immédiatement. |
| TTL expiré | Room détruite ; timers annulés ; spectateurs éventuellement connectés reçoivent `room_left` (`room_closed`) ; comptes libres. |
| Arrêt du serveur | WebSockets fermées `1001` ; rooms perdues ; comptes/jetons conservés. |
| Redémarrage | Reconnexion avec jeton → `welcome` sans room ; créer/rejoindre une nouvelle room. |

---

## 9. Hors périmètre et points ouverts

- **Reprise de partie après redémarrage** : non prévue en v1 (rooms en mémoire).
- **Remplacement par un bot / IA** après forfait ou absence : non prévu.
- **Spectateurs** : non couverts.
- **Persistance des comptes, jetons et réinitialisation** : couverte par [spec_persistance.md](spec_persistance.md) ; historique et statistiques hors v1.
- **Déploiement, observabilité, métriques, logs, supervision** : `ops` (à écrire).
- **Matchmaking et lobby avancé** : hors v1.
- **Client Godot** (gestion de la reconnexion, affichage des timers de grâce) : couvert par [spec_client_godot.md](spec_client_godot.md).
- **Multi-instance / routage sticky** : hors v1 ; les rooms sont locales au processus.
